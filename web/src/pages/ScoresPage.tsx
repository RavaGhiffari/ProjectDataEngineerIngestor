import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { fetchScores, sourceLabel, type Components, type StationScore } from '../api'
import { Card, Notice, QueryState, ScoreBadge } from '../components'
import { SCORE_GOOD, SCORE_WARN, fmtScore, todayUTC, yesterdayUTC } from '../format'

type SortKey = 'name' | 'source' | 'score' | 'completeness' | 'freshness' | 'validity' | 'slots_invalid'

function ComponentRows({ c }: { c: Components }) {
  const rows: [string, number | null, string][] = [
    ['Completeness', c.completeness, 'bobot 30'],
    ['Freshness', c.freshness, 'bobot 20'],
    ['Validity', c.validity, 'bobot 30'],
    ['Consistency', c.consistency, 'belum dinilai'],
  ]
  return (
    <div className="kv">
      {rows.map(([label, v, note]) => (
        <span key={label} className="contents">
          <span>
            {label} <small className="muted">({note})</small>
          </span>
          <span>
            <ScoreBadge value={v} />
          </span>
        </span>
      ))}
    </div>
  )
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
    <th className={num ? 'num sortable' : 'sortable'} onClick={() => toggleSort(key)}>
      {label}
      {sort.key === key ? (sort.asc ? ' ▲' : ' ▼') : ''}
    </th>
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
      <div className="page-head">
        <h2>Trust score</h2>
        <label>
          Tanggal (UTC){' '}
          <input
            type="date"
            value={date}
            max={todayUTC()}
            onChange={(e) => e.target.value && setParams({ date: e.target.value })}
          />
        </label>
      </div>

      <QueryState isLoading={isLoading} error={error} />

      {data && !data.dataset && (
        <Notice>
          Belum ada data untuk {data.date}. Jalankan ingest dulu (DAG di Airflow atau POST /api/ingest/&#123;source&#125;).
        </Notice>
      )}

      {data?.dataset && (
        <>
          <div className="grid">
            <Card title="Dataset">
              <div className={`big-score level-${levelClass(data.dataset.score)}`}>{fmtScore(data.dataset.score)}</div>
              <ComponentRows c={data.dataset} />
              <p className="muted small">
                Aturan {data.rules_version} · rata-rata antar sumber · hijau ≥ {SCORE_GOOD}, kuning ≥ {SCORE_WARN}
              </p>
            </Card>
            {data.sources.map((s) => (
              <Card key={s.source} title={sourceLabel(s.source)}>
                <div className={`big-score level-${levelClass(s.score)}`}>{fmtScore(s.score)}</div>
                <ComponentRows c={s} />
              </Card>
            ))}
          </div>

          <section className="card">
            <h3>Perbandingan sumber</h3>
            <div className="chart">
              <ResponsiveContainer width="100%" height={280}>
                <BarChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--border)" />
                  <XAxis dataKey="name" stroke="var(--text)" />
                  <YAxis domain={[0, 100]} stroke="var(--text)" />
                  <Tooltip contentStyle={{ background: 'var(--bg)', border: '1px solid var(--border)' }} />
                  <Legend />
                  <Bar dataKey="Skor" fill="var(--accent)" />
                  <Bar dataKey="Completeness" fill="#3b82f6" />
                  <Bar dataKey="Freshness" fill="#14b8a6" />
                  <Bar dataKey="Validity" fill="#f59e0b" />
                </BarChart>
              </ResponsiveContainer>
            </div>
          </section>

          <div className="toolbar">
            <h3>Stasiun ({stations.length})</h3>
            <input placeholder="Cari stasiun / sumber…" value={filter} onChange={(e) => setFilter(e.target.value)} />
          </div>
          <table>
            <thead>
              <tr>
                {header('name', 'Stasiun')}
                {header('source', 'Sumber')}
                {header('score', 'Skor', true)}
                {header('completeness', 'Completeness', true)}
                {header('freshness', 'Freshness', true)}
                {header('validity', 'Validity', true)}
                <th className="num">Slot terisi</th>
                {header('slots_invalid', 'Slot invalid', true)}
              </tr>
            </thead>
            <tbody>
              {stations.map((s) => (
                <tr key={s.station_id}>
                  <td>{s.name || <span className="muted">#{s.station_id}</span>}</td>
                  <td>{sourceLabel(s.source)}</td>
                  <td className="num">
                    <ScoreBadge value={s.score} />
                  </td>
                  <td className="num">{fmtScore(s.completeness)}</td>
                  <td className="num">{fmtScore(s.freshness)}</td>
                  <td className="num">{fmtScore(s.validity)}</td>
                  <td className="num">
                    {s.slots_filled}/{s.slots_expected}
                  </td>
                  <td className="num">{s.slots_invalid}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </>
  )
}

const levelClass = (v: number) => (v >= SCORE_GOOD ? 'good' : v >= SCORE_WARN ? 'warn' : 'bad')

function compare(a: StationScore, b: StationScore, key: SortKey): number {
  if (key === 'name' || key === 'source') return a[key].localeCompare(b[key])
  // validity null diletakkan paling bawah saat urut naik
  const av = a[key] ?? -1
  const bv = b[key] ?? -1
  return av - bv
}
