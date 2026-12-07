package api

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// listRuns mengembalikan 100 run ingestion terakhir.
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
