import type { UseQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import type { ApiError } from '../api/client'

export function Loading({ label = 'Loading' }: { label?: string }) {
  return (
    <div className="state" role="status" aria-live="polite">
      <span className="state-pulse" aria-hidden />
      <span>{label}…</span>
    </div>
  )
}

export function Empty({ title, hint }: { title: string; hint?: ReactNode }) {
  return (
    <div className="state">
      <strong>{title}</strong>
      {hint && <span className="state-hint">{hint}</span>}
    </div>
  )
}

export function ErrorState({ error, onRetry }: { error: ApiError | Error; onRetry?: () => void }) {
  const status = (error as ApiError).status
  const title =
    status === 404 ? 'No data for this security'
      : status === 501 ? 'No data source configured for this'
        : status === 503 ? 'Data source is throttling requests'
          : 'Could not load data'
  return (
    <div className="state" role="alert">
      <strong>{title}</strong>
      <span className="state-hint">{error.message}</span>
      {onRetry && status !== 404 && status !== 501 && (
        <button className="btn" onClick={onRetry}>Retry</button>
      )}
    </div>
  )
}

/**
 * Renders loading / error / empty states for a query, and children(data)
 * once data exists. Keeps showing previous data while refetching.
 */
export function QueryView<T>({
  query,
  children,
  isEmpty,
  empty,
  loadingLabel,
}: {
  query: UseQueryResult<T, ApiError>
  children: (data: T) => ReactNode
  isEmpty?: (data: T) => boolean
  empty?: ReactNode
  loadingLabel?: string
}) {
  if (query.data !== undefined) {
    if (isEmpty?.(query.data)) return <>{empty ?? <Empty title="Nothing to show" />}</>
    return <>{children(query.data)}</>
  }
  if (query.error) return <ErrorState error={query.error} onRetry={() => query.refetch()} />
  if (query.isLoading) return <Loading label={loadingLabel} />
  return <Empty title="Pick a security" hint="Type a ticker in the command line" />
}
