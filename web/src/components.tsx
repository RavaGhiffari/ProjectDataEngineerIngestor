import type { ReactNode } from 'react'
import { fmtScore, scoreLevel } from './format'

export function ScoreBadge({ value }: { value: number | null | undefined }) {
  return <span className={`badge level-${scoreLevel(value)}`}>{fmtScore(value)}</span>
}

export function StatusBadge({ status }: { status: string }) {
  const level = status === 'success' ? 'good' : status === 'failed' ? 'bad' : 'warn'
  return <span className={`badge level-${level}`}>{status}</span>
}

export function Card({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="card">
      <h3>{title}</h3>
      {children}
    </section>
  )
}

export function Notice({ kind = 'info', children }: { kind?: 'info' | 'error'; children: ReactNode }) {
  return <div className={`notice notice-${kind}`}>{children}</div>
}

export function QueryState({ isLoading, error }: { isLoading: boolean; error: Error | null }) {
  if (isLoading) return <Notice>Memuat…</Notice>
  if (error)
    return (
      <Notice kind="error">
        Gagal mengambil data: {error.message}. Pastikan backend jalan di port 8056.
      </Notice>
    )
  return null
}
