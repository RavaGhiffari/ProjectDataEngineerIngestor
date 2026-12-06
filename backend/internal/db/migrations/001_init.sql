CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE TABLE sources (
  id          TEXT PRIMARY KEY,           -- openaq | openmeteo | waqi
  name        TEXT NOT NULL,
  kind        TEXT NOT NULL,              -- station | model | index
  attribution TEXT NOT NULL
);
INSERT INTO sources (id, name, kind, attribution) VALUES
  ('openaq',    'OpenAQ',          'station', 'Data: OpenAQ'),
  ('openmeteo', 'Open-Meteo CAMS', 'model',   'Data: CAMS / Open-Meteo'),
  ('waqi',      'WAQI',            'index',   'Data: World Air Quality Index Project (aqicn.org)');

CREATE TABLE stations (
  id         BIGSERIAL PRIMARY KEY,
  source_id  TEXT NOT NULL REFERENCES sources(id),
  external_id TEXT NOT NULL,
  name       TEXT,
  lat        DOUBLE PRECISION,
  lon        DOUBLE PRECISION,
  UNIQUE (source_id, external_id)
);

-- Satu baris per eksekusi ingestion (observability sebagai data)
CREATE TABLE ingestion_runs (
  id           BIGSERIAL PRIMARY KEY,
  source_id    TEXT NOT NULL REFERENCES sources(id),
  started_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  finished_at  TIMESTAMPTZ,
  status       TEXT NOT NULL DEFAULT 'running',  -- running | success | failed
  records_in   INT NOT NULL DEFAULT 0,
  records_rejected INT NOT NULL DEFAULT 0,
  error        TEXT
);
CREATE INDEX ON ingestion_runs (source_id, started_at DESC);

-- Lapisan RAW: tidak pernah diubah/dihapus
CREATE TABLE raw_payloads (
  id         BIGSERIAL PRIMARY KEY,
  run_id     BIGINT NOT NULL REFERENCES ingestion_runs(id),
  source_id  TEXT NOT NULL REFERENCES sources(id),
  endpoint   TEXT NOT NULL,
  fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  http_status INT,
  body       JSONB NOT NULL
);

-- Lapisan NORMALIZED: semua record, termasuk yang ditolak, beserta alasannya
CREATE TABLE observations (
  ts           TIMESTAMPTZ NOT NULL,           -- UTC
  station_id   BIGINT NOT NULL REFERENCES stations(id),
  parameter    TEXT NOT NULL,                  -- pm25 pm10 o3 no2 so2 co (+ aqi_* terpisah)
  value        DOUBLE PRECISION NOT NULL,
  unit         TEXT NOT NULL,                  -- ug/m3 | index
  run_id       BIGINT NOT NULL REFERENCES ingestion_runs(id),
  raw_id       BIGINT REFERENCES raw_payloads(id),
  status       TEXT NOT NULL DEFAULT 'pending',-- pending | pass | warn | rejected
  reasons      TEXT[] NOT NULL DEFAULT '{}',
  rules_version TEXT,
  PRIMARY KEY (station_id, parameter, ts, run_id)
);
SELECT create_hypertable('observations', 'ts');

-- Lapisan CURATED: hanya yang lolos / peringatan
CREATE VIEW curated_observations AS
  SELECT * FROM observations WHERE status IN ('pass', 'warn');
