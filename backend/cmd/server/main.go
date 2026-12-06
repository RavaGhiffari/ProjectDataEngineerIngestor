package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"atmosfera/internal/config"
	"atmosfera/internal/db"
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

	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	r.Use(cors)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	r.Get("/api/pipeline/runs", listRuns(pool))

	log.Printf("Atmosfera backend listening on %s", cfg.HTTPAddr)
	log.Fatal(http.ListenAndServe(cfg.HTTPAddr, r))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:5173")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if req.Method == http.MethodOptions {
			return
		}
		next.ServeHTTP(w, req)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func listRuns(pool *pgxpool.Pool) http.HandlerFunc {
	type run struct {
		ID       int64      `json:"id"`
		Source   string     `json:"source"`
		Started  time.Time  `json:"started_at"`
		Finished *time.Time `json:"finished_at"`
		Status   string     `json:"status"`
		In       int        `json:"records_in"`
		Rejected int        `json:"records_rejected"`
		Error    *string    `json:"error"`
	}
	return func(w http.ResponseWriter, req *http.Request) {
		rows, err := pool.Query(req.Context(), `SELECT id, source_id, started_at, finished_at, status, records_in, records_rejected, error FROM ingestion_runs ORDER BY started_at DESC LIMIT 100`)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()
		out := []run{}
		for rows.Next() {
			var x run
			if err := rows.Scan(&x.ID, &x.Source, &x.Started, &x.Finished, &x.Status, &x.In, &x.Rejected, &x.Error); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			out = append(out, x)
		}
		writeJSON(w, out)
	}
}
