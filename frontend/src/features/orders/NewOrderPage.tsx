import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMemo, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { ApiError, api } from '../../api/client'
import { invalidateAfterStockChange, queryKeys } from '../../api/queries'
import type { CreateOrderInput, Product } from '../../api/types'
import { Alert, Field } from '../../components/ui'
import { errorMessage } from '../../lib/errors'
import { formatNumber, formatRupiah } from '../../lib/format'
import {
  hasOrderErrors,
  orderErrorsFromServer,
  validateOrderDraft,
  type OrderDraft,
  type OrderDraftErrors,
  type OrderLineDraft,
} from '../../lib/validation'

function newKey(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID()
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
}

const emptyLine = (): OrderLineDraft => ({ key: newKey(), sku: '', qty: '1' })
const noErrors: OrderDraftErrors = { lines: {} }

interface StockConflict {
  sku: string
  available: number
}

export function NewOrderPage() {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState<OrderDraft>(() => ({ customer: '', lines: [emptyLine()] }))
  const [errors, setErrors] = useState<OrderDraftErrors>(noErrors)
  const [conflict, setConflict] = useState<StockConflict | null>(null)
  // The same key is reused when the user retries an unchanged draft (e.g.
  // after a network error), so the server can never create the order twice.
  const idempotencyKey = useRef(newKey())

  const options = useQuery({
    queryKey: queryKeys.productOptions,
    queryFn: ({ signal }) => api.listProducts({ search: '', status: 'active', page: 1, limit: 100 }, signal),
  })
  const bySku = useMemo(() => {
    const map = new Map<string, Product>()
    for (const p of options.data?.data ?? []) map.set(p.sku, p)
    return map
  }, [options.data])

  const mutation = useMutation({
    mutationFn: (input: CreateOrderInput) => api.createOrder(input, idempotencyKey.current),
    onSuccess: async (order) => {
      await invalidateAfterStockChange(queryClient)
      queryClient.setQueryData(queryKeys.order(order.id), order)
      navigate(`/orders/${order.id}`, { state: { justCreated: true } })
    },
    onError: (err) => {
      if (!(err instanceof ApiError)) return
      if (err.isInsufficientStock && err.sku) {
        setConflict({ sku: err.sku, available: err.available ?? 0 })
        void queryClient.invalidateQueries({ queryKey: queryKeys.products })
      } else if (err.code === 'VALIDATION_FAILED') {
        setErrors(orderErrorsFromServer(err.details, draft.lines.map((l) => l.key)))
      }
    },
  })

  const changeDraft = (next: OrderDraft) => {
    setDraft(next)
    idempotencyKey.current = newKey()
    if (mutation.isError) mutation.reset()
  }

  const updateLine = (key: string, patch: Partial<OrderLineDraft>) => {
    const line = draft.lines.find((l) => l.key === key)
    if (conflict && line && line.sku.trim() === conflict.sku) setConflict(null)
    setErrors((e) => {
      if (!e.lines[key]) return e
      const lines = { ...e.lines }
      delete lines[key]
      return { ...e, lines }
    })
    changeDraft({ ...draft, lines: draft.lines.map((l) => (l.key === key ? { ...l, ...patch } : l)) })
  }

  const removeLine = (key: string) => {
    const line = draft.lines.find((l) => l.key === key)
    if (conflict && line?.sku.trim() === conflict.sku) setConflict(null)
    changeDraft({ ...draft, lines: draft.lines.filter((l) => l.key !== key) })
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    setConflict(null)
    const result = validateOrderDraft(draft)
    if (!result.ok) {
      setErrors(result.errors)
      return
    }
    setErrors(noErrors)
    mutation.mutate(result.value)
  }

  const estimatedTotal = draft.lines.reduce((sum, l) => {
    const p = bySku.get(l.sku.trim())
    const qty = Number(l.qty)
    return p && Number.isInteger(qty) && qty > 0 ? sum + p.price * qty : sum
  }, 0)

  const otherError =
    mutation.error &&
    !(mutation.error instanceof ApiError && (mutation.error.isInsufficientStock || mutation.error.code === 'VALIDATION_FAILED'))
      ? mutation.error
      : null

  return (
    <div className="page page--narrow">
      <div className="page__header">
        <h1>New sales order</h1>
        <Link to="/orders" className="button button--ghost">
          Back to orders
        </Link>
      </div>

      <form onSubmit={onSubmit} noValidate className="panel">
        <Field label="Customer" error={errors.customer}>
          {(props) => (
            <input
              {...props}
              autoFocus
              value={draft.customer}
              placeholder="e.g. Toko Sinar Jaya"
              onChange={(e) => {
                setErrors((er) => ({ ...er, customer: undefined }))
                changeDraft({ ...draft, customer: e.target.value })
              }}
              disabled={mutation.isPending}
            />
          )}
        </Field>

        <h2 className="section-title">Items</h2>
        {options.isError && (
          <Alert tone="info">
            Product suggestions could not be loaded; you can still type SKUs.{' '}
            <button type="button" className="link-button" onClick={() => void options.refetch()}>
              Retry
            </button>
          </Alert>
        )}
        <datalist id="active-skus">
          {options.data?.data.map((p) => (
            <option key={p.id} value={p.sku}>
              {p.name}
            </option>
          ))}
        </datalist>

        <div className="order-lines">
          {draft.lines.map((line, i) => {
            const product = bySku.get(line.sku.trim())
            const lineErrors = errors.lines[line.key] ?? {}
            const isConflict = conflict !== null && line.sku.trim() === conflict.sku
            return (
              <div key={line.key} className={`order-line${isConflict ? ' order-line--conflict' : ''}`}>
                <span className="order-line__index">{i + 1}</span>
                <Field
                  label="SKU"
                  error={lineErrors.sku}
                  hint={product ? `${product.name} · ${formatRupiah(product.price)} · ${formatNumber(product.stock)} in stock` : undefined}
                >
                  {(props) => (
                    <input
                      {...props}
                      list="active-skus"
                      className="mono"
                      value={line.sku}
                      onChange={(e) => updateLine(line.key, { sku: e.target.value })}
                      disabled={mutation.isPending}
                    />
                  )}
                </Field>
                <Field label="Qty" error={lineErrors.qty}>
                  {(props) => (
                    <input
                      {...props}
                      inputMode="numeric"
                      className="qty-input"
                      value={line.qty}
                      onChange={(e) => updateLine(line.key, { qty: e.target.value })}
                      disabled={mutation.isPending}
                    />
                  )}
                </Field>
                <button
                  type="button"
                  className="icon-button order-line__remove"
                  onClick={() => removeLine(line.key)}
                  disabled={mutation.isPending}
                  aria-label={`Remove line ${i + 1}`}
                >
                  ×
                </button>
                {isConflict && (
                  <div className="order-line__conflict" role="alert">
                    Not enough stock for <strong className="mono">{conflict.sku}</strong>: only{' '}
                    <strong>{formatNumber(conflict.available)}</strong> available.
                    {conflict.available > 0 && (
                      <>
                        {' '}
                        <button
                          type="button"
                          className="link-button"
                          onClick={() => updateLine(line.key, { qty: String(conflict.available) })}
                        >
                          Set qty to {conflict.available}
                        </button>
                      </>
                    )}
                  </div>
                )}
              </div>
            )
          })}
        </div>

        {errors.items && <Alert tone="error">{errors.items}</Alert>}
        {conflict && !draft.lines.some((l) => l.sku.trim() === conflict.sku) && (
          <Alert tone="error">
            Not enough stock for {conflict.sku}: only {conflict.available} available.
          </Alert>
        )}
        {otherError && <Alert tone="error">{errorMessage(otherError)}</Alert>}
        {hasOrderErrors(errors) && !errors.items && (
          <p className="field__error">Fix the highlighted fields before submitting.</p>
        )}

        <div className="order-form__footer">
          <button
            type="button"
            className="button"
            onClick={() => changeDraft({ ...draft, lines: [...draft.lines, emptyLine()] })}
            disabled={mutation.isPending}
          >
            Add item
          </button>
          <div className="order-form__total">
            <span className="muted">Estimated total</span>
            <strong>{formatRupiah(estimatedTotal)}</strong>
            <span className="muted small">Final prices are set by the server.</span>
          </div>
          <button type="submit" className="button button--primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Placing order…' : 'Place order'}
          </button>
        </div>
      </form>
    </div>
  )
}
