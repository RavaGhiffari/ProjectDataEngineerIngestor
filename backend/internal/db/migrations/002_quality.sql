-- Record yang dibuang saat normalisasi (mis. nilai kosong): tetap tersimpan dan bisa dilihat
CREATE TABLE rejected_records (
  id          BIGSERIAL PRIMARY KEY,
  run_id      BIGINT NOT NULL REFERENCES ingestion_runs(id),
  raw_id      BIGINT REFERENCES raw_payloads(id),
  source_id   TEXT NOT NULL REFERENCES sources(id),
  station_external_id TEXT,
  parameter   TEXT,
  ts          TIMESTAMPTZ,
  reason      TEXT NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX ON rejected_records (run_id);

CREATE INDEX observations_pending_idx ON observations (station_id, parameter, ts) WHERE status = 'pending';
