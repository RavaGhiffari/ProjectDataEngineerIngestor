import type { ReactNode } from 'react'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Card as UiCard, CardAction, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { fmtScore, scoreLevel, type Level } from './format'

// Kelas warna per level; dipakai badge, ikon aturan, dan angka skor besar.
export const LEVEL_BADGE: Record<Level, string> = {
  good: 'bg-good-bg text-good',
  warn: 'bg-warn-bg text-warn',
  bad: 'bg-bad-bg text-bad',
  none: 'bg-muted text-muted-foreground',
}

export const LEVEL_TEXT: Record<Level, string> = {
  good: 'text-good',
  warn: 'text-warn',
  bad: 'text-bad',
  none: 'text-muted-foreground',
}

export function LevelBadge({ level, children, className }: { level: Level; children: ReactNode; className?: string }) {
  return (
    <Badge variant="secondary" className={cn('tabular-nums', LEVEL_BADGE[level], className)}>
      {children}
    </Badge>
  )
}

export function ScoreBadge({ value }: { value: number | null | undefined }) {
  return <LevelBadge level={scoreLevel(value)}>{fmtScore(value)}</LevelBadge>
}

export function StatusBadge({ status }: { status: string }) {
  const level: Level = status === 'success' ? 'good' : status === 'failed' ? 'bad' : 'warn'
  return <LevelBadge level={level}>{status}</LevelBadge>
}

export function Card({
  title,
  action,
  className,
  children,
}: {
  title: ReactNode
  action?: ReactNode
  className?: string
  children: ReactNode
}) {
  return (
    <UiCard className={className}>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        {action && <CardAction>{action}</CardAction>}
      </CardHeader>
      <CardContent className="flex flex-col gap-3">{children}</CardContent>
    </UiCard>
  )
}

// Daftar label–nilai dua kolom.
export function Kv({ rows }: { rows: [ReactNode, ReactNode][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5">
      {rows.map(([k, v], i) => (
        <div key={i} className="contents">
          <dt className="text-muted-foreground">{k}</dt>
          <dd className="min-w-0 break-words">{v}</dd>
        </div>
      ))}
    </dl>
  )
}

export function Notice({ kind = 'info', children }: { kind?: 'info' | 'error'; children: ReactNode }) {
  return (
    <Alert variant={kind === 'error' ? 'destructive' : 'default'}>
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  )
}

export function QueryState({ isLoading, error }: { isLoading: boolean; error: Error | null }) {
  if (isLoading)
    return (
      <div className="flex flex-col gap-2" aria-label="Memuat…">
        <Skeleton className="h-4 w-1/3" />
        <Skeleton className="h-4 w-2/3" />
        <Skeleton className="h-4 w-1/2" />
      </div>
    )
  if (error)
    return (
      <Notice kind="error">
        Gagal mengambil data: {error.message}. Pastikan backend jalan di port 8056.
      </Notice>
    )
  return null
}

export function PageHead({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      <h2 className="text-xl font-semibold tracking-tight">{title}</h2>
      {children && <span className="text-sm text-muted-foreground">{children}</span>}
    </div>
  )
}

export function Muted({ className, children }: { className?: string; children: ReactNode }) {
  return <p className={cn('text-xs text-muted-foreground', className)}>{children}</p>
}
