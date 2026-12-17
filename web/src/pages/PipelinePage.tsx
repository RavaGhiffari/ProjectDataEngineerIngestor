import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { fetchRuns, sourceLabel, type Run } from '../api'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { Card, Kv, Notice, PageHead, QueryState, StatusBadge } from '../components'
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
      <PageHead title="Pipeline">
        {isFetching ? 'memperbarui…' : dataUpdatedAt ? `diperbarui ${fmtDateTime(new Date(dataUpdatedAt).toISOString())}` : ''}
        {' · otomatis tiap 30 detik'}
      </PageHead>

      <QueryState isLoading={isLoading} error={error} />

      {data && runs.length === 0 && (
        <Notice>Belum ada run. Jalankan DAG di Airflow atau panggil POST /api/ingest/&#123;source&#125;.</Notice>
      )}

      {summaries.length > 0 && (
        <div className="grid grid-cols-[repeat(auto-fill,minmax(260px,1fr))] gap-4">
          {summaries.map((s) => (
            <Card key={s.source} title={sourceLabel(s.source)}>
              <Kv
                rows={[
                  ['Run terakhir', <StatusBadge key="status" status={s.last.status} />],
                  ['Waktu', fmtDateTime(s.last.started_at)],
                  [
                    'Success rate',
                    <>
                      {s.successRate == null ? '–' : `${s.successRate.toFixed(0)}%`}{' '}
                      <span className="text-xs text-muted-foreground">({s.finished} run)</span>
                    </>,
                  ],
                  ['Record masuk', s.recordsIn.toLocaleString('id-ID')],
                  ['Record ditolak', s.rejected.toLocaleString('id-ID')],
                ]}
              />
            </Card>
          ))}
        </div>
      )}

      {runs.length > 0 && (
        <>
          <div className="flex items-center gap-2">
            <Label htmlFor="pipeline-source">Sumber</Label>
            <Select value={source} onValueChange={setSource}>
              <SelectTrigger id="pipeline-source" className="min-w-40">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">Semua</SelectItem>
                {summaries.map((s) => (
                  <SelectItem key={s.source} value={s.source}>
                    {sourceLabel(s.source)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="rounded-xl ring-1 ring-foreground/10">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>#</TableHead>
                  <TableHead>Sumber</TableHead>
                  <TableHead>Mulai</TableHead>
                  <TableHead>Durasi</TableHead>
                  <TableHead>Status</TableHead>
                  <TableHead className="text-right">Masuk</TableHead>
                  <TableHead className="text-right">Ditolak</TableHead>
                  <TableHead>Error</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {shown.map((r) => (
                  <TableRow key={r.id} className="align-top">
                    <TableCell className="text-muted-foreground">{r.id}</TableCell>
                    <TableCell>{sourceLabel(r.source)}</TableCell>
                    <TableCell>{fmtDateTime(r.started_at)}</TableCell>
                    <TableCell>{fmtDuration(r.started_at, r.finished_at)}</TableCell>
                    <TableCell>
                      <StatusBadge status={r.status} />
                    </TableCell>
                    <TableCell className="text-right tabular-nums">{r.records_in.toLocaleString('id-ID')}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {r.records_rejected.toLocaleString('id-ID')}
                    </TableCell>
                    <TableCell className="max-w-md whitespace-normal">
                      {r.error && (
                        <div className="flex flex-col items-start gap-1">
                          <Button
                            variant="link"
                            size="sm"
                            className="h-auto p-0"
                            onClick={() => setExpanded(expanded === r.id ? null : r.id)}
                          >
                            {expanded === r.id ? 'sembunyikan error' : 'lihat error'}
                          </Button>
                          {expanded === r.id && (
                            <pre className="w-full overflow-x-auto rounded-md bg-muted p-2 font-mono text-xs whitespace-pre-wrap text-bad">
                              {r.error}
                            </pre>
                          )}
                        </div>
                      )}
                    </TableCell>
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
