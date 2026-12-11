package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"atmosfera/internal/quality"
)

// listScores mengembalikan trust score untuk ?date=YYYY-MM-DD (UTC), default kemarin.
func listScores(pool *pgxpool.Pool) http.HandlerFunc {
	engine := quality.NewEngine(pool)
	return func(w http.ResponseWriter, req *http.Request) {
		now := time.Now().UTC()
		day := now.Truncate(24*time.Hour).AddDate(0, 0, -1)
		if v := req.URL.Query().Get("date"); v != "" {
			d, err := time.Parse(time.DateOnly, v)
			if err != nil || d.After(now) {
				http.Error(w, "date tidak valid (YYYY-MM-DD, tidak boleh di masa depan)", http.StatusBadRequest)
				return
			}
			day = d
		}
		rep, err := engine.Scores(req.Context(), day, now)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, rep)
	}
}
