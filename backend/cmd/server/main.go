package main

import (
	"context"
	"log"
	"net/http"

	"atmosfera/internal/api"
	"atmosfera/internal/config"
	"atmosfera/internal/db"
	"atmosfera/internal/ingest"
	"atmosfera/internal/quality"
)

func main() {
	cfg := config.Load()
	warnings, err := cfg.Validate()
	for _, w := range warnings {
		log.Printf("config: peringatan: %s", w)
	}
	if err != nil {
		log.Fatalf("config tidak valid:\n%v", err)
	}
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	area := ingest.DefaultArea
	if cfg.AreaBBox != "" {
		name := cfg.AreaName
		if name == "" {
			name = "Custom"
		}
		if area, err = ingest.ParseBBox(name, cfg.AreaBBox); err != nil {
			log.Fatalf("INGEST_BBOX: %v", err)
		}
	} else if cfg.AreaName != "" {
		log.Fatalf("INGEST_AREA_NAME diisi tanpa INGEST_BBOX")
	}
	log.Printf("area ingestion: %s (%.4f,%.4f,%.4f,%.4f)", area.Name, area.MinLat, area.MinLon, area.MaxLat, area.MaxLon)

	runner := ingest.NewRunner(pool,
		ingest.NewOpenMeteo(area),
		ingest.NewOpenAQ(cfg.OpenAQKey, area),
		ingest.NewWAQI(cfg.WAQIToken, area))
	runner.Validate = quality.NewEngine(pool).ValidatePending

	log.Printf("Atmosfera backend listening on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, api.NewRouter(pool, runner, cfg.IngestToken)))
}
