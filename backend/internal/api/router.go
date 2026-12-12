// Package api berisi router dan handler HTTP.
package api

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"atmosfera/internal/ingest"
)

// NewRouter mendaftarkan semua endpoint.
func NewRouter(pool *pgxpool.Pool, runner *ingest.Runner, ingestToken string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger, middleware.Recoverer)
	r.Use(cors)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	r.Get("/api/pipeline/runs", listRuns(pool))
	r.Get("/api/quality/scores", listScores(pool))
	r.Get("/api/stations", listStations(pool))
	r.Get("/api/observations", listObservations(pool))
	r.Get("/api/lineage", getLineage(pool))
	r.Get("/api/raw/{id}", getRaw(pool))
	r.Post("/api/ingest/{source}", ingestHandler(runner, ingestToken))
	return r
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
