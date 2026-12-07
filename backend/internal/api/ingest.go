package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"atmosfera/internal/ingest"
)

// ingestHandler menjalankan satu ingestion secara sinkron; dipanggil oleh DAG Airflow.
func ingestHandler(runner *ingest.Runner, token string) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if token == "" || req.Header.Get("X-Ingest-Token") != token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		pastDays := 1
		if v := req.URL.Query().Get("past_days"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				http.Error(w, "past_days tidak valid", http.StatusBadRequest)
				return
			}
			pastDays = n
		}
		res, err := runner.Run(req.Context(), chi.URLParam(req, "source"), pastDays)
		if res.RunID == 0 { // gagal sebelum run dibuat (sumber tidak dikenal / DB)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			w.WriteHeader(http.StatusBadGateway) // Airflow menandai task gagal
		}
		writeJSON(w, res)
	}
}
