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
