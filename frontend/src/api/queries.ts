import type { QueryClient } from '@tanstack/react-query'
import type { ProductQuery } from './types'

export const queryKeys = {
  products: ['products'] as const,
  productList: (q: ProductQuery) => ['products', 'list', q] as const,
  productOptions: ['products', 'options'] as const,
  movements: (productId: number) => ['products', productId, 'movements'] as const,
  orders: ['orders'] as const,
  orderList: (page: number, limit: number) => ['orders', 'list', page, limit] as const,
  order: (orderId: number) => ['orders', orderId] as const,
  reports: ['reports'] as const,
  summary: ['reports', 'summary'] as const,
  dailySales: (date: string) => ['reports', 'daily-sales', date] as const,
}

// Any write that touches stock can change product rows, movement history,
// summary cards and sales figures, so all of them are refetched.
export function invalidateAfterStockChange(client: QueryClient): Promise<void> {
  return Promise.all([
    client.invalidateQueries({ queryKey: queryKeys.products }),
    client.invalidateQueries({ queryKey: queryKeys.orders }),
    client.invalidateQueries({ queryKey: queryKeys.reports }),
  ]).then(() => undefined)
}
