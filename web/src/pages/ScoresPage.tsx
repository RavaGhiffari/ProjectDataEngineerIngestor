import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { fetchScores, sourceLabel, type Components, type StationScore } from '../api'
import { ArrowDown, ArrowUp } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { cn } from '@/lib/utils'
import { Card, Kv, LEVEL_TEXT, Muted, Notice, QueryState, ScoreBadge } from '../components'
import { SCORE_GOOD, SCORE_WARN, fmtScore, scoreLevel, todayUTC, yesterdayUTC } from '../format'

type SortKey = 'name' | 'source' | 'score' | 'completeness' | 'freshness' | 'validity' | 'slots_invalid'

function ComponentRows({ c }: { c: Components }) {
  const rows: [string, number | null, string][] = [
    ['Completeness', c.completeness, 'bobot 30'],
    ['Freshness', c.freshness, 'bobot 20'],
    ['Validity', c.validity, 'bobot 30'],
    ['Consistency', c.consistency, 'belum dinilai'],
  ]
  return (
    <Kv
      rows={rows.map(([label, v, note]) => [
        <>
          {label} <span className="text-xs">({note})</span>
        </>,
        <ScoreBadge key="v" value={v} />,
      ])}
    />
  )
}

function BigScore({ value }: { value: number }) {
  return <div className={cn('text-4xl font-semibold tabular-nums', LEVEL_TEXT[scoreLevel(value)])}>{fmtScore(value)}</div>
}

export default function ScoresPage() {
  const [params, setParams] = useSearchParams()
  const date = params.get('date') ?? yesterdayUTC()
  const { data, isLoading, error } = useQuery({
    queryKey: ['scores', date],
    queryFn: () => fetchScores(date),
  })
  const [sort, setSort] = useState<{ key: SortKey; asc: boolean }>({ key: 'score', asc: true })
  const [filter, setFilter] = useState('')

  const toggleSort = (key: SortKey) =>
    setSort((s) => (s.key === key ? { key, asc: !s.asc } : { key, asc: key === 'name' || key === 'source' }))

  const stations = (data?.stations ?? [])
    .filter((s) => {
      const q = filter.trim().toLowerCase()
      return !q || s.name.toLowerCase().includes(q) || s.source.includes(q)
    })
    .sort((a, b) => compare(a, b, sort.key) * (sort.asc ? 1 : -1))

  const header = (key: SortKey, label: string, num = false) => (
    <TableHead className={num ? 'text-right' : undefined}>
      <Button variant="ghost" size="sm" className={cn('h-7 px-2', num ? '-mr-2' : '-ml-2')} onClick={() => toggleSort(key)}>
        {label}
        {sort.key === key && (sort.asc ? <ArrowUp /> : <ArrowDown />)}
      </Button>
    </TableHead>
  )

  const chartData = (data?.sources ?? []).map((s) => ({
    name: sourceLabel(s.source),
    Skor: s.score,
    Completeness: s.completeness,
    Freshness: s.freshness,
    Validity: s.validity,
  }))

  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-xl font-semibold">Trust score</h2>
        <div className="flex items-center gap-2">
          <Label htmlFor="score-date">Tanggal (UTC)</Label>
          <Input
            id="score-date"
            type="date"
            className="w-auto"
            value={date}
            max={todayUTC()}
            onChange={(e) => e.target.value && setParams({ date: e.target.value })}
          />
        </div>
      </div>

      <QueryState isLoading={isLoading} error={error} />

      {data && !data.dataset && (
        <Notice>
          Belum ada data untuk {data.date}. Jalankan ingest dulu (DAG di Airflow atau POST /api/ingest/&#123;source&#125;).
        </Notice>
      )}

      {data?.dataset && (
        <>
          <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-4">
            <Card title="Dataset">
              <BigScore value={data.dataset.score} />
              <ComponentRows c={data.dataset} />
              <Muted>
                Aturan {data.rules_version} · rata-rata antar sumber · hijau ≥ {SCORE_GOOD}, kuning ≥ {SCORE_WARN}
              </Muted>
            </Card>
            {data.sources.map((s) => (
              <Card key={s.source} title={sourceLabel(s.source)}>
                <BigScore value={s.score} />
                <ComponentRows c={s} />
              </Card>
            ))}
          </div>

          <Card title="Perbandingan sumber">
            <ResponsiveContainer width="100%" height={280}>
              <BarChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
                <XAxis dataKey="name" stroke="var(--muted-foreground)" fontSize={12} />
                <YAxis domain={[0, 100]} stroke="var(--muted-foreground)" fontSize={12} />
                <Tooltip
                  cursor={{ fill: 'var(--muted)' }}
                  contentStyle={{
                    background: 'var(--popover)',
                    color: 'var(--popover-foreground)',
                    border: '1px solid var(--border)',
                    borderRadius: 8,
                    fontSize: 12,
                  }}
                />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <Bar dataKey="Skor" fill="var(--brand)" radius={[4, 4, 0, 0]} />
                <Bar dataKey="Completeness" fill="#3b82f6" radius={[4, 4, 0, 0]} />
                <Bar dataKey="Freshness" fill="#14b8a6" radius={[4, 4, 0, 0]} />
                <Bar dataKey="Validity" fill="#f59e0b" radius={[4, 4, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </Card>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <h3 className="text-base font-semibold">Stasiun ({stations.length})</h3>
            <Input
              className="w-64"
              placeholder="Cari stasiun / sumber…"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
          </div>
          <div className="rounded-xl ring-1 ring-foreground/10">
            <Table>
              <TableHeader>
                <TableRow>
                  {header('name', 'Stasiun')}
                  {header('source', 'Sumber')}
                  {header('score', 'Skor', true)}
                  {header('completeness', 'Completeness', true)}
                  {header('freshness', 'Freshness', true)}
                  {header('validity', 'Validity', true)}
                  <TableHead className="text-right">Slot terisi</TableHead>
                  {header('slots_invalid', 'Slot invalid', true)}
                </TableRow>
              </TableHeader>
              <TableBody>
                {stations.map((s) => (
                  <TableRow key={s.station_id}>
                    <TableCell>{s.name || <span className="text-muted-foreground">#{s.station_id}</span>}</TableCell>
                    <TableCell>{sourceLabel(s.source)}</TableCell>
                    <TableCell className="text-right">
                      <ScoreBadge value={s.score} />
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{fmtScore(s.completeness)}</TableCell>
                    <TableCell className="text-right tabular-nums">{fmtScore(s.freshness)}</TableCell>
                    <TableCell className="text-right tabular-nums">{fmtScore(s.validity)}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {s.slots_filled}/{s.slots_expected}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{s.slots_invalid}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        </>
      )}
    </>
  )
}

function compare(a: StationScore, b: StationScore, key: SortKey): number {
  if (key === 'name' || key === 'source') return a[key].localeCompare(b[key])
  // validity null diletakkan paling bawah saat urut naik
  const av = a[key] ?? -1
  const bv = b[key] ?? -1
  return av - bv
}
