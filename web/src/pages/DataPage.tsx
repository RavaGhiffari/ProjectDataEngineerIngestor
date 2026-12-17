import { useQuery } from '@tanstack/react-query'
import { useMemo, useState, type ReactNode } from 'react'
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
import { AlertTriangle, Check, Minus, RefreshCw, X, type LucideIcon } from 'lucide-react'
import { Button, buttonVariants } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@/components/ui/sheet'
import { cn } from '@/lib/utils'
import { Card, Kv, LEVEL_BADGE, LevelBadge, Muted, Notice, PageHead, QueryState, StatusBadge } from '../components'
import { fmtDateTime, type Level } from '../format'

const RANGES = [
  { days: 1, label: '24 jam' },
  { days: 7, label: '7 hari' },
  { days: 31, label: '31 hari' },
]

const STATUS_COLOR: Record<ObsStatus, string> = {
  pass: 'var(--good)',
  warn: 'var(--warn)',
  rejected: 'var(--bad)',
  pending: 'var(--muted-foreground)',
}

const STATUS_LEVEL: Record<ObsStatus, Level> = {
  pass: 'good',
  warn: 'warn',
  rejected: 'bad',
  pending: 'none',
}

function ObsBadge({ status }: { status: ObsStatus }) {
  return <LevelBadge level={STATUS_LEVEL[status] ?? 'none'}>{status}</LevelBadge>
}

const RULE_ICON: Record<RuleOutcome, { icon: LucideIcon; level: Level; label: string }> = {
  passed: { icon: Check, level: 'good', label: 'lolos' },
  warned: { icon: AlertTriangle, level: 'warn', label: 'peringatan' },
  failed: { icon: X, level: 'bad', label: 'gagal' },
  not_evaluated: { icon: Minus, level: 'none', label: 'tidak dievaluasi' },
}

const PRE = 'overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs'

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
      <PageHead title="Data">Klik titik di grafik untuk melihat asal-usul (lineage) datanya.</PageHead>

      <QueryState isLoading={stations.isLoading} error={stations.error} />
      {stations.data && list.length === 0 && (
        <Notice>Belum ada stasiun dengan observasi. Jalankan ingestion dulu.</Notice>
      )}

      {list.length > 0 && (
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="data-station">Stasiun</Label>
              <Select
                value={stationId != null ? String(stationId) : ''}
                onValueChange={(v) => {
                  const st = list.find((s) => s.id === Number(v))
                  setStationId(st?.id ?? null)
                  setParameter(defaultParam(st))
                  setSelected(null)
                }}
              >
                <SelectTrigger id="data-station" className="min-w-64">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {bySource.map(([src, sts]) => (
                    <SelectGroup key={src}>
                      <SelectLabel>{sourceLabel(src)}</SelectLabel>
                      {sts.map((s) => (
                        <SelectItem key={s.id} value={String(s.id)}>
                          {s.name} (#{s.id})
                        </SelectItem>
                      ))}
                    </SelectGroup>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="data-param">Parameter</Label>
              <Select
                value={parameter}
                onValueChange={(v) => {
                  setParameter(v)
                  setSelected(null)
                }}
              >
                <SelectTrigger id="data-param" className="min-w-28">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {station?.parameters.map((p) => (
                    <SelectItem key={p} value={p}>
                      {p}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="data-range">Rentang</Label>
              <Select value={String(days)} onValueChange={(v) => setDays(Number(v))}>
                <SelectTrigger id="data-range" className="min-w-28">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {RANGES.map((r) => (
                    <SelectItem key={r.days} value={String(r.days)}>
                      {r.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          </div>
          <Button variant="outline" onClick={() => setNow(new Date())}>
            <RefreshCw />
            muat ulang
          </Button>
        </div>
      )}

      {stationId != null && parameter && (
        <Card
          title={
            <>
              {station?.name} · {parameter}
              {unit && <span className="font-normal text-muted-foreground"> ({unit})</span>}
            </>
          }
          action={
            <div className="flex flex-wrap gap-3 text-xs text-muted-foreground">
              {(['pass', 'warn', 'rejected', 'pending'] as ObsStatus[])
                .filter((s) => counts[s])
                .map((s) => (
                  <span key={s} className="inline-flex items-center gap-1.5">
                    <i className="size-2 rounded-full" style={{ background: STATUS_COLOR[s] }} /> {s} {counts[s]}
                  </span>
                ))}
            </div>
          }
        >
          <QueryState isLoading={series.isLoading} error={series.error} />
          {series.data && points.length === 0 && <Notice>Tidak ada observasi pada rentang ini.</Notice>}

          {points.length > 0 && (
            <ResponsiveContainer width="100%" height={340}>
                <LineChart data={points} margin={{ top: 10, right: 16, bottom: 0, left: 0 }}>
                  <CartesianGrid stroke="var(--border)" strokeDasharray="3 3" />
                  <XAxis
                    dataKey="t"
                    type="number"
                    scale="time"
                    domain={['dataMin', 'dataMax']}
                    tickFormatter={(t: number) => fmtDateTime(new Date(t).toISOString()).replace(/\.\d\d$/, '')}
                    tick={{ fontSize: 12, fill: 'var(--muted-foreground)' }}
                    minTickGap={40}
                  />
                  <YAxis tick={{ fontSize: 12, fill: 'var(--muted-foreground)' }} width={48} />
                  <Tooltip
                    labelFormatter={(t) => fmtDateTime(new Date(Number(t)).toISOString())}
                    formatter={(v, _n, item) => [
                      `${v} ${unit} · ${(item.payload as ObservationPoint).status}`,
                      parameter,
                    ]}
                    contentStyle={{
                      background: 'var(--popover)',
                      color: 'var(--popover-foreground)',
                      border: '1px solid var(--border)',
                      borderRadius: 8,
                      fontSize: 12,
                    }}
                  />
                  <Line
                    dataKey="value"
                    stroke="var(--brand)"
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
                          style={{ fill: STATUS_COLOR[payload.status], stroke: 'var(--background)', strokeWidth: 2, cursor: 'pointer' }}
                          onClick={() => open(payload)}
                        />
                      )
                    }}
                  />
                </LineChart>
              </ResponsiveContainer>
          )}
          {points.length >= 2000 && (
            <Muted>Ditampilkan 2000 titik pertama; persempit rentang untuk melihat sisanya.</Muted>
          )}
        </Card>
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

  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="w-full overflow-y-auto data-[side=right]:sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>Lineage</SheetTitle>
          <SheetDescription>Lineage titik data</SheetDescription>
        </SheetHeader>

        <div className="flex flex-col gap-4 px-4 pb-4">
          <QueryState isLoading={isLoading} error={error} />

          {data && (
            <>
              <Card title="Nilai">
                <div className="text-3xl font-semibold tabular-nums">
                  {data.value} <span className="text-base font-normal text-muted-foreground">{data.unit}</span>
                </div>
                <Kv
                  rows={[
                    ['Parameter', data.parameter],
                    ['Waktu (jam)', fmtDateTime(data.ts)],
                    ['Status', <ObsBadge key="status" status={data.status} />],
                    ...(data.reasons.length > 0
                      ? [['Alasan', <span key="reasons" className="font-mono">{data.reasons.join(', ')}</span>] as [ReactNode, ReactNode]]
                      : []),
                    ['Versi aturan', data.rules_version ?? '–'],
                  ]}
                />
                {data.versions > 1 && (
                  <Muted>
                    Ada {data.versions} record untuk jam ini dari run berbeda; yang ditampilkan dari run #{data.run.id}.
                  </Muted>
                )}
              </Card>

              <Card title="1. Sumber">
                <Kv
                  rows={[
                    ['Penyedia', data.source.name],
                    [
                      'Stasiun',
                      <>
                        {data.station.name}{' '}
                        <span className="text-xs text-muted-foreground">({data.station.external_id})</span>
                      </>,
                    ],
                    ...(data.station.lat != null && data.station.lon != null
                      ? [
                          [
                            'Koordinat',
                            `${data.station.lat.toFixed(4)}, ${data.station.lon.toFixed(4)}`,
                          ] as [ReactNode, ReactNode],
                        ]
                      : []),
                  ]}
                />
                <Muted>{data.source.attribution}</Muted>
              </Card>

              <Card title="2. Pengambilan">
                <Kv
                  rows={[
                    [
                      'Run',
                      <span key="run" className="inline-flex items-center gap-2">
                        <Link to="/pipeline" className="text-brand underline-offset-4 hover:underline">
                          #{data.run.id}
                        </Link>
                        <StatusBadge status={data.run.status} />
                      </span>,
                    ],
                    ['Diambil', data.fetched_at ? fmtDateTime(data.fetched_at) : '–'],
                    ['HTTP', data.http_status ?? '–'],
                  ]}
                />
                {data.endpoint ? (
                  <pre className={cn(PRE, 'break-all whitespace-pre-wrap')}>{data.endpoint}</pre>
                ) : (
                  <Muted>Payload mentah tidak tersimpan untuk run ini.</Muted>
                )}
              </Card>

              <Card title="3. Potongan payload">
                {data.fragment != null ? (
                  <pre className={PRE}>{JSON.stringify(data.fragment, null, 2)}</pre>
                ) : (
                  <Muted>Potongan untuk titik ini tidak ditemukan di payload.</Muted>
                )}
                {data.raw_id != null && (
                  <div className="flex flex-wrap items-center gap-2">
                    <Button variant="outline" size="sm" onClick={() => setShowRaw((v) => !v)}>
                      {showRaw ? 'sembunyikan payload lengkap' : 'lihat payload lengkap'}
                    </Button>
                    <a
                      href={`/api/raw/${data.raw_id}`}
                      target="_blank"
                      rel="noreferrer"
                      className={buttonVariants({ variant: 'link', size: 'sm' })}
                    >
                      buka JSON mentah ↗
                    </a>
                  </div>
                )}
                {showRaw && (
                  <>
                    <QueryState isLoading={raw.isLoading} error={raw.error} />
                    {raw.data && (
                      <pre className={cn(PRE, 'max-h-96')}>{JSON.stringify(raw.data.body, null, 2)}</pre>
                    )}
                  </>
                )}
              </Card>

              <Card title="4. Transformasi">
                <ol className="ml-5 list-decimal space-y-1">
                  {data.transformations.map((t, i) => (
                    <li key={i}>{t}</li>
                  ))}
                </ol>
              </Card>

              <Card title="5. Aturan kualitas">
                <ul className="flex flex-col gap-3">
                  {data.rules.map((r) => {
                    const o = RULE_ICON[r.result]
                    const Icon = o.icon
                    return (
                      <li key={r.id} title={o.label} className="flex gap-3">
                        <span
                          className={cn(
                            'mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full',
                            LEVEL_BADGE[o.level],
                          )}
                        >
                          <Icon className="size-3" />
                          <span className="sr-only">{o.label}</span>
                        </span>
                        <span>
                          <span className="font-mono">{r.id}</span>{' '}
                          <span className="text-xs text-muted-foreground">
                            ({r.severity === 'rejected' ? 'tolak' : 'peringatan'})
                          </span>
                          <br />
                          {r.description}
                          {r.threshold && <span className="text-xs text-muted-foreground"> · {r.threshold}</span>}
                        </span>
                      </li>
                    )
                  })}
                </ul>
              </Card>
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
