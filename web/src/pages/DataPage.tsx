import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import {
  fetchLineage,
  fetchObservations,
  fetchRaw,
  fetchStations,
  sourceLabel,
  type ObsStatus,
  type ObservationPoint,
  type RuleOutcome,
  type Station,
} from '../api'
import { Card, Notice, QueryState, StatusBadge } from '../components'
import { fmtDateTime } from '../format'

const RANGES = [
  { days: 1, label: '24 jam' },
  { days: 7, label: '7 hari' },
  { days: 31, label: '31 hari' },
]

const STATUS_COLOR: Record<ObsStatus, string> = {
  pass: 'var(--good)',
  warn: 'var(--warn)',
  rejected: 'var(--bad)',
  pending: 'var(--muted)',
}

const STATUS_LEVEL: Record<ObsStatus, string> = {
  pass: 'good',
  warn: 'warn',
  rejected: 'bad',
  pending: 'none',
}

function ObsBadge({ status }: { status: ObsStatus }) {
  return <span className={`badge level-${STATUS_LEVEL[status] ?? 'none'}`}>{status}</span>
}

const RULE_ICON: Record<RuleOutcome, { icon: string; level: string; label: string }> = {
  passed: { icon: '✓', level: 'good', label: 'lolos' },
  warned: { icon: '⚠', level: 'warn', label: 'peringatan' },
  failed: { icon: '✗', level: 'bad', label: 'gagal' },
  not_evaluated: { icon: '–', level: 'none', label: 'tidak dievaluasi' },
}

// Parameter yang paling sering dicari dipilih duluan kalau stasiun punya.
const PREFERRED = ['pm25', 'aqi', 'pm10']

function defaultParam(st: Station | undefined): string {
  if (!st) return ''
  return PREFERRED.find((p) => st.parameters.includes(p)) ?? st.parameters[0] ?? ''
}

interface Selected {
  stationId: number
  parameter: string
  ts: string
  runId: number
}

export default function DataPage() {
  const stations = useQuery({ queryKey: ['stations'], queryFn: fetchStations })
  const [pickedStation, setStationId] = useState<number | null>(null)
  const [pickedParam, setParameter] = useState('')
  const [days, setDays] = useState(7)
  const [now, setNow] = useState(() => new Date())
  const [selected, setSelected] = useState<Selected | null>(null)

  const list = useMemo(() => stations.data ?? [], [stations.data])
  // Sebelum user memilih, pakai stasiun pertama dan parameter default-nya.
  const stationId = pickedStation ?? list[0]?.id ?? null
  const station = list.find((s) => s.id === stationId)
  const parameter = pickedParam || (station ? defaultParam(station) : '')

  const { from, to } = useMemo(() => {
    const t = new Date(now)
    const f = new Date(t.getTime() - days * 24 * 3600 * 1000)
    return { from: f.toISOString(), to: t.toISOString() }
  }, [now, days])

  const series = useQuery({
    queryKey: ['observations', stationId, parameter, from, to],
    queryFn: () => fetchObservations(stationId!, parameter, from, to),
    enabled: stationId != null && parameter !== '',
  })

  const bySource = useMemo(() => {
    const m = new Map<string, Station[]>()
    for (const s of list) m.set(s.source, [...(m.get(s.source) ?? []), s])
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b))
  }, [list])

  const points = useMemo(
    () => (series.data ?? []).map((p) => ({ ...p, t: new Date(p.ts).getTime() })),
    [series.data],
  )
  const unit = points[0]?.unit ?? ''
  const counts = points.reduce<Record<string, number>>((m, p) => ({ ...m, [p.status]: (m[p.status] ?? 0) + 1 }), {})

  const open = (p: ObservationPoint) =>
    stationId != null && setSelected({ stationId, parameter, ts: p.ts, runId: p.run_id })

  return (
    <>
      <div className="page-head">
        <h2>Data</h2>
        <span className="muted">Klik titik di grafik untuk melihat asal-usul (lineage) datanya.</span>
      </div>

      <QueryState isLoading={stations.isLoading} error={stations.error} />
      {stations.data && list.length === 0 && (
        <Notice>Belum ada stasiun dengan observasi. Jalankan ingestion dulu.</Notice>
      )}

      {list.length > 0 && (
        <div className="toolbar">
          <div className="toolbar-group">
            <label>
              Stasiun{' '}
              <select
                value={stationId ?? ''}
                onChange={(e) => {
                  const st = list.find((s) => s.id === Number(e.target.value))
                  setStationId(st?.id ?? null)
                  setParameter(defaultParam(st))
                  setSelected(null)
                }}
              >
                {bySource.map(([src, sts]) => (
                  <optgroup key={src} label={sourceLabel(src)}>
                    {sts.map((s) => (
                      <option key={s.id} value={s.id}>
                        {s.name} (#{s.id})
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
            </label>
            <label>
              Parameter{' '}
              <select
                value={parameter}
                onChange={(e) => {
                  setParameter(e.target.value)
                  setSelected(null)
                }}
              >
                {station?.parameters.map((p) => (
                  <option key={p} value={p}>
                    {p}
                  </option>
                ))}
              </select>
            </label>
            <label>
              Rentang{' '}
              <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
                {RANGES.map((r) => (
                  <option key={r.days} value={r.days}>
                    {r.label}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <button className="link" onClick={() => setNow(new Date())}>
            muat ulang
          </button>
        </div>
      )}

      {stationId != null && parameter && (
        <section className="card">
          <div className="toolbar">
            <h3>
              {station?.name} · {parameter}
              {unit && <span className="muted"> ({unit})</span>}
            </h3>
            <span className="legend">
              {(['pass', 'warn', 'rejected', 'pending'] as ObsStatus[])
                .filter((s) => counts[s])
                .map((s) => (
                  <span key={s}>
                    <i className="dot" style={{ background: STATUS_COLOR[s] }} /> {s} {counts[s]}
                  </span>
                ))}
            </span>
          </div>

          <QueryState isLoading={series.isLoading} error={series.error} />
          {series.data && points.length === 0 && <Notice>Tidak ada observasi pada rentang ini.</Notice>}

          {points.length > 0 && (
            <div className="chart">
              <ResponsiveContainer width="100%" height={340}>
                <LineChart data={points} margin={{ top: 10, right: 16, bottom: 0, left: 0 }}>
                  <CartesianGrid stroke="var(--border)" strokeDasharray="3 3" />
                  <XAxis
                    dataKey="t"
                    type="number"
                    scale="time"
                    domain={['dataMin', 'dataMax']}
                    tickFormatter={(t: number) => fmtDateTime(new Date(t).toISOString()).replace(/\.\d\d$/, '')}
                    tick={{ fontSize: 12, fill: 'var(--muted)' }}
                    minTickGap={40}
                  />
                  <YAxis tick={{ fontSize: 12, fill: 'var(--muted)' }} width={48} />
                  <Tooltip
                    labelFormatter={(t) => fmtDateTime(new Date(Number(t)).toISOString())}
                    formatter={(v, _n, item) => [
                      `${v} ${unit} · ${(item.payload as ObservationPoint).status}`,
                      parameter,
                    ]}
                    contentStyle={{ background: 'var(--surface)', border: '1px solid var(--border)' }}
                  />
                  <Line
                    dataKey="value"
                    stroke="var(--accent)"
                    strokeWidth={1.5}
                    isAnimationActive={false}
                    dot={(props) => {
                      const { cx, cy, payload, index } = props as {
                        cx?: number
                        cy?: number
                        index: number
                        payload: ObservationPoint
                      }
                      if (cx == null || cy == null) return <g key={index} />
                      return (
                        <circle
                          key={index}
                          cx={cx}
                          cy={cy}
                          r={payload.status === 'pass' ? 2.5 : 4}
                          style={{ fill: STATUS_COLOR[payload.status], cursor: 'pointer' }}
                          onClick={() => open(payload)}
                        />
                      )
                    }}
                    activeDot={(props) => {
                      const { cx, cy, payload } = props as { cx?: number; cy?: number; payload: ObservationPoint }
                      if (cx == null || cy == null) return <g />
                      return (
                        <circle
                          cx={cx}
                          cy={cy}
                          r={6}
                          style={{ fill: STATUS_COLOR[payload.status], stroke: 'var(--surface)', strokeWidth: 2, cursor: 'pointer' }}
                          onClick={() => open(payload)}
                        />
                      )
                    }}
                  />
                </LineChart>
              </ResponsiveContainer>
            </div>
          )}
          {points.length >= 2000 && (
            <p className="muted small">Ditampilkan 2000 titik pertama; persempit rentang untuk melihat sisanya.</p>
          )}
        </section>
      )}

      {selected && (
        <LineageDrawer
          key={`${selected.stationId}|${selected.parameter}|${selected.ts}|${selected.runId}`}
          sel={selected}
          onClose={() => setSelected(null)}
        />
      )}
    </>
  )
}

function LineageDrawer({ sel, onClose }: { sel: Selected; onClose: () => void }) {
  const { data, isLoading, error } = useQuery({
    queryKey: ['lineage', sel.stationId, sel.parameter, sel.ts, sel.runId],
    queryFn: () => fetchLineage(sel.stationId, sel.parameter, sel.ts, sel.runId),
  })
  const [showRaw, setShowRaw] = useState(false)
  const raw = useQuery({
    queryKey: ['raw', data?.raw_id],
    queryFn: () => fetchRaw(data!.raw_id!),
    enabled: showRaw && data?.raw_id != null,
  })

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <>
      <div className="drawer-backdrop" onClick={onClose} />
      <aside className="drawer" role="dialog" aria-label="Lineage titik data">
        <div className="drawer-head">
          <h3>Lineage</h3>
          <button className="link" onClick={onClose} aria-label="Tutup">
            ✕
          </button>
        </div>

        <QueryState isLoading={isLoading} error={error} />

        {data && (
          <div className="drawer-body">
            <Card title="Nilai">
              <div className="big-value">
                {data.value} <span className="muted">{data.unit}</span>
              </div>
              <div className="kv">
                <span>Parameter</span>
                <span>{data.parameter}</span>
                <span>Waktu (jam)</span>
                <span>{fmtDateTime(data.ts)}</span>
                <span>Status</span>
                <span>
                  <ObsBadge status={data.status} />
                </span>
                {data.reasons.length > 0 && (
                  <>
                    <span>Alasan</span>
                    <span className="mono">{data.reasons.join(', ')}</span>
                  </>
                )}
                <span>Versi aturan</span>
                <span>{data.rules_version ?? '–'}</span>
              </div>
              {data.versions > 1 && (
                <p className="muted small">
                  Ada {data.versions} record untuk jam ini dari run berbeda; yang ditampilkan dari run #{data.run.id}.
                </p>
              )}
            </Card>

            <Card title="1. Sumber">
              <div className="kv">
                <span>Penyedia</span>
                <span>{data.source.name}</span>
                <span>Stasiun</span>
                <span>
                  {data.station.name} <small className="muted">({data.station.external_id})</small>
                </span>
                {data.station.lat != null && data.station.lon != null && (
                  <>
                    <span>Koordinat</span>
                    <span>
                      {data.station.lat.toFixed(4)}, {data.station.lon.toFixed(4)}
                    </span>
                  </>
                )}
              </div>
              <p className="muted small">{data.source.attribution}</p>
            </Card>

            <Card title="2. Pengambilan">
              <div className="kv">
                <span>Run</span>
                <span>
                  <Link to="/pipeline">#{data.run.id}</Link> <StatusBadge status={data.run.status} />
                </span>
                <span>Diambil</span>
                <span>{data.fetched_at ? fmtDateTime(data.fetched_at) : '–'}</span>
                <span>HTTP</span>
                <span>{data.http_status ?? '–'}</span>
              </div>
              {data.endpoint ? (
                <pre className="code wrap">{data.endpoint}</pre>
              ) : (
                <p className="muted small">Payload mentah tidak tersimpan untuk run ini.</p>
              )}
            </Card>

            <Card title="3. Potongan payload">
              {data.fragment != null ? (
                <pre className="code">{JSON.stringify(data.fragment, null, 2)}</pre>
              ) : (
                <p className="muted small">Potongan untuk titik ini tidak ditemukan di payload.</p>
              )}
              {data.raw_id != null && (
                <div className="toolbar small">
                  <button className="link" onClick={() => setShowRaw((v) => !v)}>
                    {showRaw ? 'sembunyikan payload lengkap' : 'lihat payload lengkap'}
                  </button>
                  <a href={`/api/raw/${data.raw_id}`} target="_blank" rel="noreferrer">
                    buka JSON mentah ↗
                  </a>
                </div>
              )}
              {showRaw && (
                <>
                  <QueryState isLoading={raw.isLoading} error={raw.error} />
                  {raw.data && <pre className="code tall">{JSON.stringify(raw.data.body, null, 2)}</pre>}
                </>
              )}
            </Card>

            <Card title="4. Transformasi">
              <ol className="steps">
                {data.transformations.map((t, i) => (
                  <li key={i}>{t}</li>
                ))}
              </ol>
            </Card>

            <Card title="5. Aturan kualitas">
              <ul className="rules">
                {data.rules.map((r) => {
                  const o = RULE_ICON[r.result]
                  return (
                    <li key={r.id} title={o.label}>
                      <span className={`rule-icon level-${o.level}`}>{o.icon}</span>
                      <span>
                        <span className="mono">{r.id}</span>{' '}
                        <small className="muted">({r.severity === 'rejected' ? 'tolak' : 'peringatan'})</small>
                        <br />
                        {r.description}
                        {r.threshold && <small className="muted"> · {r.threshold}</small>}
                      </span>
                    </li>
                  )
                })}
              </ul>
            </Card>
          </div>
        )}
      </aside>
    </>
  )
}
