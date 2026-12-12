import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { fetchRuns, sourceLabel, type Run } from '../api'
import { Card, Notice, QueryState, StatusBadge } from '../components'
import { fmtDateTime, fmtDuration } from '../format'

interface SourceSummary {
  source: string
  last: Run
  successRate: number | null
  finished: number
  rejected: number
  recordsIn: number
}

// Ringkasan dihitung dari 100 run terakhir yang dikirim backend.
function summarize(runs: Run[]): SourceSummary[] {
  const bySource = new Map<string, Run[]>()
  for (const r of runs) {
    const list = bySource.get(r.source) ?? []
    list.push(r)
    bySource.set(r.source, list)
  }
  return [...bySource.entries()]
    .map(([source, list]) => {
      const finished = list.filter((r) => r.status !== 'running')
      const ok = finished.filter((r) => r.status === 'success').length
      return {
        source,
        last: list[0], // backend mengurutkan started_at DESC
        successRate: finished.length ? (100 * ok) / finished.length : null,
        finished: finished.length,
        rejected: list.reduce((n, r) => n + r.records_rejected, 0),
        recordsIn: list.reduce((n, r) => n + r.records_in, 0),
      }
    })
    .sort((a, b) => a.source.localeCompare(b.source))
}

export default function PipelinePage() {
  const { data, isLoading, error, dataUpdatedAt, isFetching } = useQuery({
    queryKey: ['runs'],
    queryFn: fetchRuns,
    refetchInterval: 30_000,
  })
  const [source, setSource] = useState('all')
  const [expanded, setExpanded] = useState<number | null>(null)

  const runs = data ?? []
  const summaries = summarize(runs)
  const shown = source === 'all' ? runs : runs.filter((r) => r.source === source)

  return (
    <>
      <div className="page-head">
        <h2>Pipeline</h2>
        <span className="muted">
          {isFetching ? 'memperbarui…' : dataUpdatedAt ? `diperbarui ${fmtDateTime(new Date(dataUpdatedAt).toISOString())}` : ''}
          {' · otomatis tiap 30 detik'}
        </span>
      </div>

      <QueryState isLoading={isLoading} error={error} />

      {data && runs.length === 0 && (
        <Notice>Belum ada run. Jalankan DAG di Airflow atau panggil POST /api/ingest/&#123;source&#125;.</Notice>
      )}

      {summaries.length > 0 && (
        <div className="grid">
          {summaries.map((s) => (
            <Card key={s.source} title={sourceLabel(s.source)}>
              <div className="kv">
                <span>Run terakhir</span>
                <span>
                  <StatusBadge status={s.last.status} />
                </span>
                <span>Waktu</span>
                <span>{fmtDateTime(s.last.started_at)}</span>
                <span>Success rate</span>
                <span>
                  {s.successRate == null ? '–' : `${s.successRate.toFixed(0)}%`}{' '}
                  <small className="muted">({s.finished} run)</small>
                </span>
                <span>Record masuk</span>
                <span>{s.recordsIn.toLocaleString('id-ID')}</span>
                <span>Record ditolak</span>
                <span>{s.rejected.toLocaleString('id-ID')}</span>
              </div>
            </Card>
          ))}
        </div>
      )}

      {runs.length > 0 && (
        <>
          <div className="toolbar">
            <label>
              Sumber{' '}
              <select value={source} onChange={(e) => setSource(e.target.value)}>
                <option value="all">Semua</option>
                {summaries.map((s) => (
                  <option key={s.source} value={s.source}>
                    {sourceLabel(s.source)}
                  </option>
                ))}
              </select>
            </label>
          </div>
          <table>
            <thead>
              <tr>
                <th>#</th>
                <th>Sumber</th>
                <th>Mulai</th>
                <th>Durasi</th>
                <th>Status</th>
                <th className="num">Masuk</th>
                <th className="num">Ditolak</th>
                <th>Error</th>
              </tr>
            </thead>
            <tbody>
              {shown.map((r) => (
                <tr key={r.id}>
                  <td className="muted">{r.id}</td>
                  <td>{sourceLabel(r.source)}</td>
                  <td>{fmtDateTime(r.started_at)}</td>
                  <td>{fmtDuration(r.started_at, r.finished_at)}</td>
                  <td>
                    <StatusBadge status={r.status} />
                  </td>
                  <td className="num">{r.records_in.toLocaleString('id-ID')}</td>
                  <td className="num">{r.records_rejected.toLocaleString('id-ID')}</td>
                  <td className="error-cell">
                    {r.error &&
                      (expanded === r.id ? (
                        <button className="link" onClick={() => setExpanded(null)}>
                          <pre>{r.error}</pre>
                        </button>
                      ) : (
                        <button className="link" onClick={() => setExpanded(r.id)}>
                          lihat error
                        </button>
                      ))}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </>
  )
}
