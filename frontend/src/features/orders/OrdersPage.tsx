import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../../api/client'
import { queryKeys } from '../../api/queries'
import { OrderStatusBadge } from '../../components/StatusBadge'
import { EmptyState, ErrorState, Pagination, SkeletonRows } from '../../components/ui'
import { formatDateTime, formatRupiah } from '../../lib/format'

const PAGE_SIZE = 20

export function OrdersPage() {
  const navigate = useNavigate()
  const [page, setPage] = useState(1)
  const orders = useQuery({
    queryKey: queryKeys.orderList(page, PAGE_SIZE),
    queryFn: ({ signal }) => api.listOrders(page, PAGE_SIZE, signal),
    placeholderData: keepPreviousData,
  })

  return (
    <div className="page">
      <div className="page__header">
        <h1>Sales orders</h1>
        <Link to="/orders/new" className="button button--primary">
          New order
        </Link>
      </div>

      {orders.isError && !orders.data ? (
        <ErrorState error={orders.error} onRetry={() => void orders.refetch()} retrying={orders.isFetching} />
      ) : orders.data && orders.data.data.length === 0 ? (
        <EmptyState
          title="No orders yet"
          action={
            <Link to="/orders/new" className="button button--primary">
              Create the first order
            </Link>
          }
        />
      ) : (
        <>
          <div className="table-wrap">
            <table className="table table--clickable">
              <thead>
                <tr>
                  <th>Order</th>
                  <th>Customer</th>
                  <th className="num">Items</th>
                  <th className="num">Total</th>
                  <th>Status</th>
                  <th>Created</th>
                </tr>
              </thead>
              <tbody>
                {orders.isPending ? (
                  <SkeletonRows rows={6} columns={6} />
                ) : (
                  orders.data.data.map((o) => (
                    <tr key={o.id} onClick={() => navigate(`/orders/${o.id}`)}>
                      <td>
                        <Link to={`/orders/${o.id}`} onClick={(e) => e.stopPropagation()}>
                          #{o.id}
                        </Link>
                      </td>
                      <td>{o.customer}</td>
                      <td className="num">{o.item_count}</td>
                      <td className="num nowrap">{formatRupiah(o.total)}</td>
                      <td>
                        <OrderStatusBadge status={o.status} />
                      </td>
                      <td className="nowrap">{formatDateTime(o.created_at)}</td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          {orders.data && (
            <Pagination
              page={orders.data.page}
              limit={orders.data.limit}
              total={orders.data.total}
              onPage={setPage}
              disabled={orders.isFetching}
            />
          )}
        </>
      )}
    </div>
  )
}
