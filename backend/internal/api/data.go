package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"atmosfera/internal/ingest"
	"atmosfera/internal/quality"
)

const (
	defaultRange   = 7 * 24 * time.Hour
	maxRange       = 31 * 24 * time.Hour
	maxSeriesPoint = 2000
)

// listStations mengembalikan stasiun beserta parameter yang punya observasi.
func listStations(pool *pgxpool.Pool) http.HandlerFunc {
	type station struct {
		ID         int64    `json:"id"`
		Source     string   `json:"source"`
		Name       string   `json:"name"`
		Lat        *float64 `json:"lat"`
		Lon        *float64 `json:"lon"`
		Parameters []string `json:"parameters"`
	}
	return func(w http.ResponseWriter, req *http.Request) {
		rows, err := pool.Query(req.Context(), `
			SELECT s.id, s.source_id, COALESCE(s.name, s.external_id), s.lat, s.lon,
			       COALESCE((SELECT array_agg(DISTINCT o.parameter ORDER BY o.parameter)
			                 FROM observations o WHERE o.station_id = s.id), '{}')
			FROM stations s ORDER BY s.source_id, s.name`)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		out := []station{}
		for rows.Next() {
			var x station
			if err := rows.Scan(&x.ID, &x.Source, &x.Name, &x.Lat, &x.Lon, &x.Parameters); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if len(x.Parameters) > 0 {
				out = append(out, x)
			}
		}
		writeJSON(w, out)
	}
}

type seriesQuery struct {
	StationID int64
	Parameter string
	From, To  time.Time
}

// parseSeriesQuery memvalidasi ?station_id=&parameter=&from=&to= (RFC3339).
// Default 7 hari terakhir, maksimal 31 hari.
func parseSeriesQuery(q url.Values, now time.Time) (seriesQuery, error) {
	var s seriesQuery
	id, err := strconv.ParseInt(q.Get("station_id"), 10, 64)
	if err != nil || id <= 0 {
		return s, errors.New("station_id wajib berupa angka positif")
	}
	s.StationID = id
	if s.Parameter = q.Get("parameter"); s.Parameter == "" {
		return s, errors.New("parameter wajib diisi")
	}
	s.To = now
	if v := q.Get("to"); v != "" {
		if s.To, err = time.Parse(time.RFC3339, v); err != nil {
			return s, errors.New("to tidak valid (RFC3339)")
		}
	}
	s.From = s.To.Add(-defaultRange)
	if v := q.Get("from"); v != "" {
		if s.From, err = time.Parse(time.RFC3339, v); err != nil {
			return s, errors.New("from tidak valid (RFC3339)")
		}
	}
	if !s.From.Before(s.To) {
		return s, errors.New("from harus sebelum to")
	}
	if s.To.Sub(s.From) > maxRange {
		return s, errors.New("rentang maksimal 31 hari")
	}
	return s, nil
}

// listObservations mengembalikan satu titik per jam: record diterima (pass/warn) diutamakan,
// lalu run terbaru. Record ditolak tetap muncul bila tidak ada versi lain.
func listObservations(pool *pgxpool.Pool) http.HandlerFunc {
	type point struct {
		TS      time.Time `json:"ts"`
		Value   float64   `json:"value"`
		Unit    string    `json:"unit"`
		Status  string    `json:"status"`
		Reasons []string  `json:"reasons"`
		RunID   int64     `json:"run_id"`
	}
	return func(w http.ResponseWriter, req *http.Request) {
		s, err := parseSeriesQuery(req.URL.Query(), time.Now().UTC())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		rows, err := pool.Query(req.Context(), `
			SELECT ts, value, unit, status, reasons, run_id FROM (
			  SELECT DISTINCT ON (ts) ts, value, unit, status, reasons, run_id
			  FROM observations
			  WHERE station_id = $1 AND parameter = $2 AND ts >= $3 AND ts <= $4
			  ORDER BY ts, (status IN ('pass','warn')) DESC, run_id DESC
			) p ORDER BY ts LIMIT $5`, s.StationID, s.Parameter, s.From, s.To, maxSeriesPoint)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer rows.Close()
		out := []point{}
		for rows.Next() {
			var x point
			if err := rows.Scan(&x.TS, &x.Value, &x.Unit, &x.Status, &x.Reasons, &x.RunID); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			out = append(out, x)
		}
		writeJSON(w, out)
	}
}

type lineageQuery struct {
	StationID int64
	Parameter string
	TS        time.Time
	RunID     int64 // 0 = pilih seperti listObservations
}

func parseLineageQuery(q url.Values) (lineageQuery, error) {
	var l lineageQuery
	id, err := strconv.ParseInt(q.Get("station_id"), 10, 64)
	if err != nil || id <= 0 {
		return l, errors.New("station_id wajib berupa angka positif")
	}
	l.StationID = id
	if l.Parameter = q.Get("parameter"); l.Parameter == "" {
		return l, errors.New("parameter wajib diisi")
	}
	if l.TS, err = time.Parse(time.RFC3339, q.Get("ts")); err != nil {
		return l, errors.New("ts wajib diisi (RFC3339)")
	}
	if v := q.Get("run_id"); v != "" {
		if l.RunID, err = strconv.ParseInt(v, 10, 64); err != nil || l.RunID <= 0 {
			return l, errors.New("run_id harus angka positif")
		}
	}
	return l, nil
}

// getLineage merangkai asal-usul satu titik data: sumber, endpoint, run, payload mentah,
// transformasi, dan hasil tiap aturan validasi.
func getLineage(pool *pgxpool.Pool) http.HandlerFunc {
	type source struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Attribution string `json:"attribution"`
	}
	type station struct {
		ID         int64    `json:"id"`
		ExternalID string   `json:"external_id"`
		Name       string   `json:"name"`
		Lat        *float64 `json:"lat"`
		Lon        *float64 `json:"lon"`
	}
	type run struct {
		ID       int64      `json:"id"`
		Started  time.Time  `json:"started_at"`
		Finished *time.Time `json:"finished_at"`
		Status   string     `json:"status"`
	}
	type lineage struct {
		Source          source               `json:"source"`
		Station         station              `json:"station"`
		Parameter       string               `json:"parameter"`
		TS              time.Time            `json:"ts"`
		Value           float64              `json:"value"`
		Unit            string               `json:"unit"`
		Status          string               `json:"status"`
		Reasons         []string             `json:"reasons"`
		RulesVersion    *string              `json:"rules_version"`
		Run             run                  `json:"run"`
		RawID           *int64               `json:"raw_id"`
		Endpoint        *string              `json:"endpoint"`
		FetchedAt       *time.Time           `json:"fetched_at"`
		HTTPStatus      *int                 `json:"http_status"`
		Fragment        any                  `json:"fragment"`
		Transformations []string             `json:"transformations"`
		Rules           []quality.RuleResult `json:"rules"`
		Versions        int                  `json:"versions"` // jumlah record untuk jam ini (semua run)
	}
	return func(w http.ResponseWriter, req *http.Request) {
		l, err := parseLineageQuery(req.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var x lineage
		var body []byte
		err = pool.QueryRow(req.Context(), `
			SELECT src.id, src.name, COALESCE(src.attribution, ''),
			       st.id, st.external_id, COALESCE(st.name, st.external_id), st.lat, st.lon,
			       o.parameter, o.ts, o.value, o.unit, o.status, o.reasons, o.rules_version,
			       r.id, r.started_at, r.finished_at, r.status,
			       rp.id, rp.endpoint, rp.fetched_at, rp.http_status, rp.body,
			       (SELECT count(*) FROM observations v
			        WHERE v.station_id = o.station_id AND v.parameter = o.parameter AND v.ts = o.ts)
			FROM observations o
			JOIN stations st ON st.id = o.station_id
			JOIN sources src ON src.id = st.source_id
			JOIN ingestion_runs r ON r.id = o.run_id
			LEFT JOIN raw_payloads rp ON rp.id = o.raw_id
			WHERE o.station_id = $1 AND o.parameter = $2 AND o.ts = $3 AND ($4::bigint = 0 OR o.run_id = $4::bigint)
			ORDER BY (o.status IN ('pass','warn')) DESC, o.run_id DESC
			LIMIT 1`, l.StationID, l.Parameter, l.TS, l.RunID).Scan(
			&x.Source.ID, &x.Source.Name, &x.Source.Attribution,
			&x.Station.ID, &x.Station.ExternalID, &x.Station.Name, &x.Station.Lat, &x.Station.Lon,
			&x.Parameter, &x.TS, &x.Value, &x.Unit, &x.Status, &x.Reasons, &x.RulesVersion,
			&x.Run.ID, &x.Run.Started, &x.Run.Finished, &x.Run.Status,
			&x.RawID, &x.Endpoint, &x.FetchedAt, &x.HTTPStatus, &body, &x.Versions)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "titik data tidak ditemukan", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if x.Endpoint != nil {
			red := ingest.Redact(*x.Endpoint)
			x.Endpoint = &red
		}
		if body != nil {
			ep := ""
			if x.Endpoint != nil {
				ep = *x.Endpoint
			}
			// Fragmen gagal diekstrak bukan alasan menggagalkan lineage: biarkan null.
			x.Fragment, _ = ingest.ExtractFragment(x.Source.ID, ep, body, x.Parameter, x.TS)
		}
		x.Transformations = ingest.Transformations(x.Source.ID, x.Parameter)
		x.Rules = quality.EvaluateRuleResults(x.Parameter, x.Status, x.Reasons)
		writeJSON(w, x)
	}
}

// getRaw mengembalikan satu raw payload utuh, endpoint diredaksi.
func getRaw(pool *pgxpool.Pool) http.HandlerFunc {
	type raw struct {
		ID         int64           `json:"id"`
		RunID      int64           `json:"run_id"`
		Source     string          `json:"source"`
		Endpoint   string          `json:"endpoint"`
		FetchedAt  time.Time       `json:"fetched_at"`
		HTTPStatus *int            `json:"http_status"`
		Body       json.RawMessage `json:"body"`
	}
	return func(w http.ResponseWriter, req *http.Request) {
		id, err := strconv.ParseInt(chi.URLParam(req, "id"), 10, 64)
		if err != nil || id <= 0 {
			http.Error(w, "id harus angka positif", http.StatusBadRequest)
			return
		}
		var x raw
		var body []byte
		err = pool.QueryRow(req.Context(), `
			SELECT id, run_id, source_id, endpoint, fetched_at, http_status, body
			FROM raw_payloads WHERE id = $1`, id).Scan(
			&x.ID, &x.RunID, &x.Source, &x.Endpoint, &x.FetchedAt, &x.HTTPStatus, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			http.Error(w, "raw payload tidak ditemukan", http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		x.Endpoint = ingest.Redact(x.Endpoint)
		x.Body = body
		writeJSON(w, x)
	}
}
