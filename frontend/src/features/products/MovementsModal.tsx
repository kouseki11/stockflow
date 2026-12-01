import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { api } from '../../api/client'
import { queryKeys } from '../../api/queries'
import type { Product } from '../../api/types'
import { EmptyState, ErrorState, Modal, SkeletonRows } from '../../components/ui'
import { formatDateTime, formatNumber } from '../../lib/format'

export function MovementsModal({ product, onClose }: { product: Product; onClose: () => void }) {
  const history = useQuery({
    queryKey: queryKeys.movements(product.id),
    queryFn: ({ signal }) => api.listMovements(product.id, signal),
  })

  return (
    <Modal title={`Stock history · ${product.sku}`} onClose={onClose} width="lg">
      {history.isError ? (
        <ErrorState error={history.error} onRetry={() => void history.refetch()} retrying={history.isFetching} />
      ) : history.data && history.data.data.length === 0 ? (
        <EmptyState title="No movements yet" text="Stock adjustments and orders for this product will show up here." />
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>When</th>
                <th>Change</th>
                <th>Note</th>
              </tr>
            </thead>
            <tbody>
              {history.isPending ? (
                <SkeletonRows rows={4} columns={3} />
              ) : (
                history.data.data.map((m) => (
                  <tr key={m.id}>
                    <td className="nowrap">{formatDateTime(m.created_at)}</td>
                    <td className={`num movement movement--${m.type}`}>
                      {m.type === 'in' ? '+' : '−'}
                      {formatNumber(m.qty)}
                    </td>
                    <td>
                      {m.order_id ? (
                        <Link to={`/orders/${m.order_id}`} onClick={onClose}>
                          {m.note ?? `Order #${m.order_id}`}
                        </Link>
                      ) : (
                        (m.note ?? <span className="muted">—</span>)
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      )}
    </Modal>
  )
}
