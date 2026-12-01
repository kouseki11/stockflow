import type { Product } from '../api/types'

export const LOW_STOCK_THRESHOLD = 10

export type StockStatus = 'inactive' | 'out' | 'low' | 'ok'

export function stockStatus(p: Pick<Product, 'is_active' | 'stock'>): StockStatus {
  if (!p.is_active) return 'inactive'
  if (p.stock === 0) return 'out'
  if (p.stock <= LOW_STOCK_THRESHOLD) return 'low'
  return 'ok'
}

export const stockStatusLabel: Record<StockStatus, string> = {
  inactive: 'Inactive',
  out: 'Out of stock',
  low: 'Low stock',
  ok: 'Active',
}
