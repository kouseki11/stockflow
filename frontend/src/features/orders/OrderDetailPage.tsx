import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { ApiError, api } from '../../api/client'
import { invalidateAfterStockChange, queryKeys } from '../../api/queries'
import type { Order } from '../../api/types'
import { OrderStatusBadge } from '../../components/StatusBadge'
import { Alert, ConfirmDialog, EmptyState, ErrorState } from '../../components/ui'
import { useToast } from '../../components/toastContext'
import { errorMessage } from '../../lib/errors'
import { formatDateTime, formatNumber, formatRupiah } from '../../lib/format'

export function OrderDetailPage() {
  const params = useParams()
  const orderId = Number(params.id)
  const valid = Number.isInteger(orderId) && orderId > 0
  const location = useLocation()
  const justCreated = (location.state as { justCreated?: boolean } | null)?.justCreated === true

  const order = useQuery({
    queryKey: queryKeys.order(orderId),
    queryFn: ({ signal }) => api.getOrder(orderId, signal),
    enabled: valid,
    retry: (count, err) => !(err instanceof ApiError && err.status === 404) && count < 1,
  })

  const notFound = !valid || (order.error instanceof ApiError && order.error.status === 404)

  return (
    <div className="page page--narrow">
      <div className="page__header">
        <h1>{valid ? `Order #${orderId}` : 'Order'}</h1>
        <Link to="/orders" className="button button--ghost">
          Back to orders
        </Link>
      </div>
      {notFound ? (
        <EmptyState title="Order not found" text="It may have been mistyped or never existed." />
      ) : order.isError ? (
        <ErrorState error={order.error} onRetry={() => void order.refetch()} retrying={order.isFetching} />
      ) : order.isPending ? (
        <div className="panel">
          <span className="skeleton skeleton--block" />
        </div>
      ) : (
        <OrderDetail order={order.data} justCreated={justCreated} />
      )}
    </div>
  )
}

function OrderDetail({ order, justCreated }: { order: Order; justCreated: boolean }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [confirming, setConfirming] = useState(false)
  const [restored, setRestored] = useState<Order['items'] | null>(null)

  const cancel = useMutation({
    mutationFn: () => api.cancelOrder(order.id),
    onSuccess: async (updated) => {
      queryClient.setQueryData(queryKeys.order(updated.id), updated)
      await invalidateAfterStockChange(queryClient)
      setRestored(updated.items)
      setConfirming(false)
      toast(`Order #${updated.id} cancelled, stock restored`)
    },
    onError: (err) => {
      if (err instanceof ApiError && err.code === 'ORDER_ALREADY_CANCELLED') {
        void queryClient.invalidateQueries({ queryKey: queryKeys.order(order.id) })
      }
    },
  })

  return (
    <>
      {justCreated && order.status === 'CREATED' && !restored && (
        <Alert tone="success" title="Order created">
          Total computed by the server: <strong>{formatRupiah(order.total)}</strong>
        </Alert>
      )}
      {restored && (
        <Alert tone="success" title="Stock restored">
          {restored.map((i) => `${i.sku} +${formatNumber(i.qty)}`).join(', ')}. <Link to="/">View products</Link>
        </Alert>
      )}

      <section className="panel">
        <dl className="order-meta">
          <div>
            <dt>Customer</dt>
            <dd>{order.customer}</dd>
          </div>
          <div>
            <dt>Status</dt>
            <dd>
              <OrderStatusBadge status={order.status} />
            </dd>
          </div>
          <div>
            <dt>Created</dt>
            <dd>{formatDateTime(order.created_at)}</dd>
          </div>
          {order.cancelled_at && (
            <div>
              <dt>Cancelled</dt>
              <dd>{formatDateTime(order.cancelled_at)}</dd>
            </div>
          )}
        </dl>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>SKU</th>
                <th>Product</th>
                <th className="num">Qty</th>
                <th className="num">Unit price</th>
                <th className="num">Subtotal</th>
              </tr>
            </thead>
            <tbody>
              {order.items.map((i) => (
                <tr key={i.id}>
                  <td className="mono">{i.sku}</td>
                  <td>{i.name}</td>
                  <td className="num">{formatNumber(i.qty)}</td>
                  <td className="num nowrap">{formatRupiah(i.unit_price)}</td>
                  <td className="num nowrap">{formatRupiah(i.subtotal)}</td>
                </tr>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td colSpan={4} className="num">
                  Total
                </td>
                <td className="num nowrap total">{formatRupiah(order.total)}</td>
              </tr>
            </tfoot>
          </table>
        </div>

        {order.status === 'CREATED' && (
          <div className="panel__actions">
            <button type="button" className="button button--danger" onClick={() => setConfirming(true)}>
              Cancel order
            </button>
          </div>
        )}
      </section>

      {confirming && (
        <ConfirmDialog
          title={`Cancel order #${order.id}?`}
          message={`Stock for ${order.items.length} item(s) will be returned to inventory. This cannot be undone.`}
          confirmLabel="Cancel order"
          pendingLabel="Cancelling..."
          tone="danger"
          pending={cancel.isPending}
          error={cancel.error ? errorMessage(cancel.error) : undefined}
          onConfirm={() => cancel.mutate()}
          onClose={() => {
            setConfirming(false)
            cancel.reset()
          }}
        />
      )}
    </>
  )
}
