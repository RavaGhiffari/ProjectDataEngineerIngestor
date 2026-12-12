// Ambang warna skor. Ubah di sini bila kebijakan berubah.
export const SCORE_GOOD = 80
export const SCORE_WARN = 50

export type Level = 'good' | 'warn' | 'bad' | 'none'

export function scoreLevel(v: number | null | undefined): Level {
  if (v == null) return 'none'
  if (v >= SCORE_GOOD) return 'good'
  if (v >= SCORE_WARN) return 'warn'
  return 'bad'
}

export const fmtScore = (v: number | null | undefined) => (v == null ? '–' : v.toFixed(1))

const dtf = new Intl.DateTimeFormat('id-ID', {
  day: '2-digit',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})

export const fmtDateTime = (iso: string) => dtf.format(new Date(iso))

export function fmtDuration(startIso: string, endIso: string | null): string {
  if (!endIso) return '–'
  const ms = new Date(endIso).getTime() - new Date(startIso).getTime()
  if (ms < 1000) return `${ms} ms`
  const s = ms / 1000
  if (s < 60) return `${s.toFixed(1)} d`
  return `${Math.floor(s / 60)} m ${Math.round(s % 60)} d`
}

// Tanggal UTC kemarin dalam format YYYY-MM-DD, sama dengan default backend.
export function yesterdayUTC(): string {
  const d = new Date()
  d.setUTCDate(d.getUTCDate() - 1)
  return d.toISOString().slice(0, 10)
}

export const todayUTC = () => new Date().toISOString().slice(0, 10)
