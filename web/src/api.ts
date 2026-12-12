// Tipe di file ini disalin manual dari struct Go di backend/internal/api dan
// backend/internal/quality. Kalau JSON backend berubah, ubah juga di sini.

export type RunStatus = 'running' | 'success' | 'failed'

export interface Run {
  id: number
  source: string
  started_at: string
  finished_at: string | null
  status: RunStatus
  records_in: number
  records_rejected: number
  error: string | null
}

export interface Components {
  score: number
  completeness: number
  freshness: number
  validity: number | null
  consistency: number | null
}

export interface SourceScore extends Components {
  source: string
}

export interface StationScore extends Components {
  station_id: number
  source: string
  name: string
  slots_filled: number
  slots_expected: number
  slots_invalid: number
}

export interface Report {
  date: string
  rules_version: string
  dataset: Components | null
  sources: SourceScore[]
  stations: StationScore[]
}

async function getJSON<T>(path: string): Promise<T> {
  const res = await fetch(path)
  if (!res.ok) {
    const body = (await res.text()).trim()
    throw new Error(body || `${res.status} ${res.statusText}`)
  }
  return res.json() as Promise<T>
}

export const fetchRuns = () => getJSON<Run[]>('/api/pipeline/runs')

export const fetchScores = (date: string) =>
  getJSON<Report>(`/api/quality/scores?date=${encodeURIComponent(date)}`)

export const SOURCE_LABELS: Record<string, string> = {
  openaq: 'OpenAQ',
  openmeteo: 'Open-Meteo (CAMS)',
  waqi: 'WAQI',
}

export const sourceLabel = (id: string) => SOURCE_LABELS[id] ?? id

// ---- F5: data & lineage (backend/internal/api/data.go) ----

export interface Station {
  id: number
  source: string
  name: string
  lat: number | null
  lon: number | null
  parameters: string[]
}

export type ObsStatus = 'pass' | 'warn' | 'rejected' | 'pending'

export interface ObservationPoint {
  ts: string
  value: number
  unit: string
  status: ObsStatus
  reasons: string[]
  run_id: number
}

export type RuleOutcome = 'passed' | 'warned' | 'failed' | 'not_evaluated'

export interface RuleResult {
  id: string
  description: string
  threshold: string
  severity: 'rejected' | 'warn'
  result: RuleOutcome
}

export interface Lineage {
  source: { id: string; name: string; attribution: string }
  station: { id: number; external_id: string; name: string; lat: number | null; lon: number | null }
  parameter: string
  ts: string
  value: number
  unit: string
  status: ObsStatus
  reasons: string[]
  rules_version: string | null
  run: { id: number; started_at: string; finished_at: string | null; status: RunStatus }
  raw_id: number | null
  endpoint: string | null
  fetched_at: string | null
  http_status: number | null
  fragment: unknown
  transformations: string[]
  rules: RuleResult[]
  versions: number
}

export interface RawPayload {
  id: number
  run_id: number
  source: string
  endpoint: string
  fetched_at: string
  http_status: number | null
  body: unknown
}

export const fetchStations = () => getJSON<Station[]>('/api/stations')

export const fetchObservations = (stationId: number, parameter: string, from: string, to: string) =>
  getJSON<ObservationPoint[]>(
    `/api/observations?${new URLSearchParams({ station_id: String(stationId), parameter, from, to })}`,
  )

export const fetchLineage = (stationId: number, parameter: string, ts: string, runId?: number) => {
  const q = new URLSearchParams({ station_id: String(stationId), parameter, ts })
  if (runId) q.set('run_id', String(runId))
  return getJSON<Lineage>(`/api/lineage?${q}`)
}

export const fetchRaw = (id: number) => getJSON<RawPayload>(`/api/raw/${id}`)
