import type { OrderStatus, Product } from '../api/types'
import { stockStatus, stockStatusLabel } from '../lib/stock'

export function StockBadge({ product }: { product: Pick<Product, 'is_active' | 'stock'> }) {
  const status = stockStatus(product)
  return <span className={`badge badge--${status}`}>{stockStatusLabel[status]}</span>
}

export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  return (
    <span className={`badge ${status === 'CREATED' ? 'badge--ok' : 'badge--inactive'}`}>
      {status === 'CREATED' ? 'Created' : 'Cancelled'}
    </span>
  )
}
