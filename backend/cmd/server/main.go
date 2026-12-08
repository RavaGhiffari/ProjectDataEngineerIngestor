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
	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	runner := ingest.NewRunner(pool, ingest.NewOpenMeteo(), ingest.NewOpenAQ(cfg.OpenAQKey), ingest.NewWAQI(cfg.WAQIToken))
	runner.Validate = quality.NewEngine(pool).ValidatePending

	log.Printf("Atmosfera backend listening on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, api.NewRouter(pool, runner, cfg.IngestToken)))
}
