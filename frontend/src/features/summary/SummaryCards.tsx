import { useQuery } from '@tanstack/react-query'
import { api } from '../../api/client'
import { queryKeys } from '../../api/queries'
import { formatNumber, formatRupiah, jakartaToday } from '../../lib/format'

function Card({ label, value, detail, onClick, tone }: {
  label: string
  value: string
  detail?: string
  onClick?: () => void
  tone?: 'warn'
}) {
  const body = (
    <>
      <span className="card__label">{label}</span>
      <span className="card__value">{value}</span>
      {detail && <span className="card__detail">{detail}</span>}
    </>
  )
  const className = `card${tone ? ` card--${tone}` : ''}`
  return onClick ? (
    <button type="button" className={`${className} card--clickable`} onClick={onClick}>
      {body}
    </button>
  ) : (
    <div className={className}>{body}</div>
  )
}

export function SummaryCards({ onShowLowStock }: { onShowLowStock: () => void }) {
  const today = jakartaToday()
  const summary = useQuery({ queryKey: queryKeys.summary, queryFn: ({ signal }) => api.summary(signal) })
  const sales = useQuery({
    queryKey: queryKeys.dailySales(today),
    queryFn: ({ signal }) => api.dailySales(today, signal),
  })

  if (summary.isError) {
    return (
      <div className="cards cards--error" role="alert">
        Summary unavailable.{' '}
        <button type="button" className="link-button" onClick={() => void summary.refetch()}>
          Retry
        </button>
      </div>
    )
  }

  const s = summary.data
  const placeholder = '—'
  return (
    <section className="cards" aria-label="Inventory summary" aria-busy={summary.isPending}>
      <Card label="Total products" value={s ? formatNumber(s.total_products) : placeholder} />
      <Card label="Active products" value={s ? formatNumber(s.active_products) : placeholder} />
      <Card label="Total stock value" value={s ? formatRupiah(s.total_stock_value) : placeholder} />
      <Card
        label="Low stock"
        value={s ? formatNumber(s.low_stock_count) : placeholder}
        detail={s ? `Active, ≤ ${s.low_stock_threshold} units · show` : undefined}
        tone={s && s.low_stock_count > 0 ? 'warn' : undefined}
        onClick={onShowLowStock}
      />
      <Card
        label="Sales today"
        value={sales.data ? formatRupiah(sales.data.revenue) : sales.isError ? 'Unavailable' : placeholder}
        detail={
          sales.data
            ? `${sales.data.order_count} order(s) · ${formatNumber(sales.data.units_sold)} unit(s)`
            : undefined
        }
      />
    </section>
  )
}
