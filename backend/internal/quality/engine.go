package quality

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Engine struct{ Pool *pgxpool.Pool }

func NewEngine(pool *pgxpool.Pool) *Engine { return &Engine{Pool: pool} }

type series struct {
	station   int64
	parameter string
}

// ValidatePending menilai semua observasi berstatus pending dalam satu transaksi.
// Advisory lock membuat run yang bersamaan antre, agar duplikat tidak lolos.
func (e *Engine) ValidatePending(ctx context.Context) error {
	return pgx.BeginFunc(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('atmosfera.quality'))`); err != nil {
			return err
		}
		pending, err := loadPending(ctx, tx)
		if err != nil {
			return fmt.Errorf("baca pending: %w", err)
		}
		for s, recs := range pending {
			accepted, err := loadAccepted(ctx, tx, s, recs)
			if err != nil {
				return fmt.Errorf("baca riwayat: %w", err)
			}
			batch := &pgx.Batch{}
			for _, r := range Evaluate(s.parameter, accepted, recs) {
				batch.Queue(`UPDATE observations SET status=$5, reasons=$6, rules_version=$7
					WHERE station_id=$1 AND parameter=$2 AND ts=$3 AND run_id=$4`,
					s.station, s.parameter, r.TS, r.RunID, r.Status, r.Reasons, Version)
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return fmt.Errorf("simpan status: %w", err)
			}
		}
		return nil
	})
}

func loadPending(ctx context.Context, tx pgx.Tx) (map[series][]Record, error) {
	rows, err := tx.Query(ctx, `SELECT o.station_id, o.parameter, o.ts, o.run_id, i.started_at, o.value, o.unit
		FROM observations o JOIN ingestion_runs i ON i.id = o.run_id WHERE o.status = 'pending'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[series][]Record{}
	for rows.Next() {
		var s series
		var r Record
		if err := rows.Scan(&s.station, &s.parameter, &r.TS, &r.RunID, &r.RunStarted, &r.Value, &r.Unit); err != nil {
			return nil, err
		}
		out[s] = append(out[s], r)
	}
	return out, rows.Err()
}

// loadAccepted mengambil record pass/warn yang relevan: rentang waktu pending plus jendela lonjakan.
func loadAccepted(ctx context.Context, tx pgx.Tx, s series, pending []Record) ([]Record, error) {
	var from, to time.Time
	for _, r := range pending {
		if from.IsZero() || r.TS.Before(from) {
			from = r.TS
		}
		if r.TS.After(to) {
			to = r.TS
		}
	}
	rows, err := tx.Query(ctx, `SELECT ts, run_id, value, unit, status, reasons FROM observations
		WHERE station_id=$1 AND parameter=$2 AND ts BETWEEN $3 AND $4 AND status IN ('pass','warn')`,
		s.station, s.parameter, from.Add(-spikeWindow), to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.TS, &r.RunID, &r.Value, &r.Unit, &r.Status, &r.Reasons); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
