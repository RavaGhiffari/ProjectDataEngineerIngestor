// Package ingest menarik data dari sumber publik: simpan raw, normalisasi, catat run.
package ingest

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Response adalah satu respons HTTP mentah dari sumber.
type Response struct {
	Endpoint string
	Status   int
	Body     []byte
}

// Observation adalah record ternormalisasi (UTC, ug/m3 atau index).
type Observation struct {
	TS        time.Time
	Station   Station
	Parameter string
	Value     float64
	Unit      string
	RawIndex  int // indeks Response asal record ini
}

type Station struct {
	ExternalID string
	Name       string
	Lat, Lon   float64
}

// Rejected adalah record yang tidak bisa dinormalisasi (mis. null); dihitung di run.
type Adapter interface {
	ID() string
	// Fetch mengambil respons mentah. pastDays membatasi riwayat bila didukung.
	Fetch(ctx context.Context, c *http.Client, pastDays int) ([]Response, error)
	// Normalize mengubah respons mentah menjadi observasi; rejected = jumlah nilai yang dibuang.
	Normalize(resps []Response) (obs []Observation, rejected int, err error)
}

type Result struct {
	RunID    int64  `json:"run_id"`
	Source   string `json:"source"`
	Status   string `json:"status"`
	In       int    `json:"records_in"`
	Rejected int    `json:"records_rejected"`
	Error    string `json:"error,omitempty"`
}

type Runner struct {
	Pool     *pgxpool.Pool
	Adapters map[string]Adapter
	Client   *http.Client
}

func NewRunner(pool *pgxpool.Pool, adapters ...Adapter) *Runner {
	m := map[string]Adapter{}
	for _, a := range adapters {
		m[a.ID()] = a
	}
	return &Runner{Pool: pool, Adapters: m, Client: &http.Client{Timeout: 30 * time.Second}}
}

// Run menjalankan satu ingestion untuk satu sumber dan selalu mencatat run-nya.
func (r *Runner) Run(ctx context.Context, source string, pastDays int) (Result, error) {
	a, ok := r.Adapters[source]
	if !ok {
		return Result{}, fmt.Errorf("sumber tidak dikenal: %s", source)
	}
	var runID int64
	if err := r.Pool.QueryRow(ctx, `INSERT INTO ingestion_runs(source_id) VALUES($1) RETURNING id`, source).Scan(&runID); err != nil {
		return Result{}, err
	}
	res := Result{RunID: runID, Source: source}

	in, rej, err := r.execute(ctx, a, runID, pastDays)
	res.In, res.Rejected = in, rej
	status, errText := "success", (*string)(nil)
	if err != nil {
		status = "failed"
		s := err.Error()
		errText = &s
		res.Error = s
		log.Printf("ingest %s run %d gagal: %v", source, runID, err)
	}
	res.Status = status
	// context baru: run harus tetap tercatat walau ctx request dibatalkan
	uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, uerr := r.Pool.Exec(uctx, `UPDATE ingestion_runs SET finished_at=now(), status=$2, records_in=$3, records_rejected=$4, error=$5 WHERE id=$1`,
		runID, status, in, rej, errText); uerr != nil {
		return res, uerr
	}
	return res, err
}

func (r *Runner) execute(ctx context.Context, a Adapter, runID int64, pastDays int) (int, int, error) {
	var resps []Response
	var err error
	backoff := time.Second
	for attempt := 1; attempt <= 3; attempt++ {
		resps, err = a.Fetch(ctx, r.Client, pastDays)
		if err == nil {
			break
		}
		if attempt < 3 {
			log.Printf("ingest %s percobaan %d gagal: %v (ulang dalam %s)", a.ID(), attempt, err, backoff)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return 0, 0, ctx.Err()
			}
			backoff *= 2
		}
	}
	if err != nil {
		return 0, 0, fmt.Errorf("fetch: %w", err)
	}

	// Lapisan RAW: simpan sebelum transformasi apa pun.
	rawIDs := make([]int64, len(resps))
	for i, rp := range resps {
		if err := r.Pool.QueryRow(ctx, `INSERT INTO raw_payloads(run_id, source_id, endpoint, http_status, body) VALUES($1,$2,$3,$4,$5::jsonb) RETURNING id`,
			runID, a.ID(), rp.Endpoint, rp.Status, string(rp.Body)).Scan(&rawIDs[i]); err != nil {
			return 0, 0, fmt.Errorf("simpan raw: %w", err)
		}
	}

	obs, rejected, err := a.Normalize(resps)
	if err != nil {
		return 0, rejected, fmt.Errorf("normalize: %w", err)
	}

	stationIDs := map[string]int64{}
	batch := &pgx.Batch{}
	for _, o := range obs {
		sid, ok := stationIDs[o.Station.ExternalID]
		if !ok {
			if err := r.Pool.QueryRow(ctx, `INSERT INTO stations(source_id, external_id, name, lat, lon) VALUES($1,$2,$3,$4,$5)
				ON CONFLICT (source_id, external_id) DO UPDATE SET name=EXCLUDED.name RETURNING id`,
				a.ID(), o.Station.ExternalID, o.Station.Name, o.Station.Lat, o.Station.Lon).Scan(&sid); err != nil {
				return 0, rejected, fmt.Errorf("upsert station: %w", err)
			}
			stationIDs[o.Station.ExternalID] = sid
		}
		batch.Queue(`INSERT INTO observations(ts, station_id, parameter, value, unit, run_id, raw_id) VALUES($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT DO NOTHING`, o.TS, sid, o.Parameter, o.Value, o.Unit, runID, rawIDs[o.RawIndex])
	}
	br := r.Pool.SendBatch(ctx, batch)
	for range obs {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return 0, rejected, fmt.Errorf("simpan observasi: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return 0, rejected, err
	}
	return len(obs), rejected, nil
}

func get(ctx context.Context, c *http.Client, url string, headers map[string]string) (Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Response{}, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return Response{}, err
	}
	if resp.StatusCode >= 400 {
		return Response{}, fmt.Errorf("HTTP %d dari %s", resp.StatusCode, url)
	}
	return Response{Endpoint: url, Status: resp.StatusCode, Body: body}, nil
}
