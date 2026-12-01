import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api } from '../../api/client'
import { queryKeys } from '../../api/queries'
import type { Product, ProductQuery, ProductStatusFilter } from '../../api/types'
import { StockBadge } from '../../components/StatusBadge'
import { Alert, EmptyState, ErrorState, Pagination, SkeletonRows } from '../../components/ui'
import { useDebounce } from '../../hooks/useDebounce'
import { errorMessage } from '../../lib/errors'
import { formatDateTime, formatNumber, formatRupiah, timeAgo } from '../../lib/format'
import { SummaryCards } from '../summary/SummaryCards'
import { AdjustStockModal } from './AdjustStockModal'
import { DeleteProductDialog } from './DeleteProductDialog'
import { MovementsModal } from './MovementsModal'
import { ProductFormModal } from './ProductFormModal'

const PAGE_SIZE = 20
const COLUMNS = 7

const filters: { value: ProductStatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'low_stock', label: 'Low stock' },
]

type Dialog =
  | { kind: 'create' }
  | { kind: 'edit' | 'adjust' | 'history' | 'delete'; product: Product }
  | null

export function ProductsPage() {
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<ProductStatusFilter>('all')
  const [dialog, setDialog] = useState<Dialog>(null)
  const debouncedSearch = useDebounce(search, 300)

  // The page belongs to one search/filter combination; changing either
  // starts again from page 1.
  const filterKey = `${debouncedSearch}\u0000${status}`
  const [paging, setPaging] = useState({ filterKey, page: 1 })
  const page = paging.filterKey === filterKey ? paging.page : 1
  const setPage = (next: number) => setPaging({ filterKey, page: next })

  const query: ProductQuery = { search: debouncedSearch, status, page, limit: PAGE_SIZE }
  const products = useQuery({
    queryKey: queryKeys.productList(query),
    queryFn: ({ signal }) => api.listProducts(query, signal),
    placeholderData: keepPreviousData,
  })

  const filtered = debouncedSearch.trim() !== '' || status !== 'all'
  const clearFilters = () => {
    setSearch('')
    setStatus('all')
  }
  const close = () => setDialog(null)

  return (
    <div className="page">
      <SummaryCards onShowLowStock={() => setStatus('low_stock')} />

      <div className="page__header">
        <h1>Products</h1>
        <button type="button" className="button button--primary" onClick={() => setDialog({ kind: 'create' })}>
          New product
        </button>
      </div>

      <div className="toolbar">
        <input
          type="search"
          className="toolbar__search"
          placeholder="Search by SKU or name"
          aria-label="Search products"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <div className="filter-tabs" role="group" aria-label="Filter products">
          {filters.map((f) => (
            <button
              key={f.value}
              type="button"
              className={status === f.value ? 'is-selected' : ''}
              aria-pressed={status === f.value}
              onClick={() => setStatus(f.value)}
            >
              {f.label}
            </button>
          ))}
        </div>
      </div>

      {products.isError && products.data && (
        <Alert tone="error">
          Could not refresh the list: {errorMessage(products.error)}{' '}
          <button type="button" className="link-button" onClick={() => void products.refetch()}>
            Retry
          </button>
        </Alert>
      )}

      {products.isError && !products.data ? (
        <ErrorState error={products.error} onRetry={() => void products.refetch()} retrying={products.isFetching} />
      ) : products.data && products.data.data.length === 0 ? (
        filtered ? (
          <EmptyState
            title="No products match"
            text="Try a different search or filter."
            action={
              <button type="button" className="button" onClick={clearFilters}>
                Clear filters
              </button>
            }
          />
        ) : (
          <EmptyState
            title="No products yet"
            text="Add your first product to start tracking stock."
            action={
              <button type="button" className="button button--primary" onClick={() => setDialog({ kind: 'create' })}>
                New product
              </button>
            }
          />
        )
      ) : (
        <>
          <div className={`table-wrap${products.isPlaceholderData ? ' is-stale' : ''}`}>
            <table className="table">
              <thead>
                <tr>
                  <th>SKU</th>
                  <th>Name</th>
                  <th className="num">Price</th>
                  <th className="num">Stock</th>
                  <th>Status</th>
                  <th>Last movement</th>
                  <th className="actions-col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {products.isPending ? (
                  <SkeletonRows rows={8} columns={COLUMNS} />
                ) : (
                  products.data.data.map((p) => (
                    <tr key={p.id} className={p.is_active ? '' : 'is-inactive'}>
                      <td className="mono">{p.sku}</td>
                      <td>{p.name}</td>
                      <td className="num nowrap">{formatRupiah(p.price)}</td>
                      <td className="num">{formatNumber(p.stock)}</td>
                      <td>
                        <StockBadge product={p} />
                      </td>
                      <td className="nowrap" title={p.last_movement_at ? formatDateTime(p.last_movement_at) : undefined}>
                        {timeAgo(p.last_movement_at)}
                      </td>
                      <td className="actions">
                        <button type="button" className="button button--small" onClick={() => setDialog({ kind: 'adjust', product: p })}>
                          Adjust stock
                        </button>
                        <button type="button" className="button button--small button--ghost" onClick={() => setDialog({ kind: 'history', product: p })}>
                          History
                        </button>
                        <button type="button" className="button button--small button--ghost" onClick={() => setDialog({ kind: 'edit', product: p })}>
                          Edit
                        </button>
                        <button
                          type="button"
                          className="button button--small button--ghost button--danger-text"
                          onClick={() => setDialog({ kind: 'delete', product: p })}
                        >
                          Delete
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
          {products.data && (
            <Pagination
              page={products.data.page}
              limit={products.data.limit}
              total={products.data.total}
              onPage={setPage}
              disabled={products.isFetching}
            />
          )}
        </>
      )}

      {dialog?.kind === 'create' && <ProductFormModal onClose={close} />}
      {dialog?.kind === 'edit' && <ProductFormModal product={dialog.product} onClose={close} />}
      {dialog?.kind === 'adjust' && <AdjustStockModal product={dialog.product} onClose={close} />}
      {dialog?.kind === 'history' && <MovementsModal product={dialog.product} onClose={close} />}
      {dialog?.kind === 'delete' && <DeleteProductDialog product={dialog.product} onClose={close} />}
    </div>
  )
}
