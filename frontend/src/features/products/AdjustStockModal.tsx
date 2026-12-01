import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { ApiError, api } from '../../api/client'
import { invalidateAfterStockChange, queryKeys } from '../../api/queries'
import type { Product, StockAdjustmentInput } from '../../api/types'
import { Alert, Field, Modal } from '../../components/ui'
import { useToast } from '../../components/toastContext'
import { errorMessage } from '../../lib/errors'
import { formatNumber } from '../../lib/format'
import { validateStockAdjustment, type StockAdjustmentErrors, type StockAdjustmentForm } from '../../lib/validation'

export function AdjustStockModal({ product, onClose }: { product: Product; onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [form, setForm] = useState<StockAdjustmentForm>({ type: 'in', qty: '', note: '' })
  const [errors, setErrors] = useState<StockAdjustmentErrors>({})
  const [submitted, setSubmitted] = useState(false)

  const mutation = useMutation({
    mutationFn: (input: StockAdjustmentInput) => api.adjustStock(product.id, input),
    onSuccess: async ({ product: updated, movement }) => {
      await invalidateAfterStockChange(queryClient)
      toast(`${updated.sku}: ${movement.type === 'in' ? '+' : '−'}${movement.qty}, stock is now ${formatNumber(updated.stock)}`)
      onClose()
    },
    onError: (err) => {
      if (err instanceof ApiError && err.isInsufficientStock) {
        // The list may be showing an older stock level; refresh it.
        void queryClient.invalidateQueries({ queryKey: queryKeys.products })
      }
    },
  })

  const update = (patch: Partial<StockAdjustmentForm>) => {
    const next = { ...form, ...patch }
    setForm(next)
    if (submitted) {
      const result = validateStockAdjustment(next)
      setErrors(result.ok ? {} : result.errors)
    }
    if (mutation.isError) mutation.reset()
  }

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    setSubmitted(true)
    const result = validateStockAdjustment(form)
    if (!result.ok) {
      setErrors(result.errors)
      return
    }
    setErrors({})
    mutation.mutate(result.value)
  }

  const qty = /^\d+$/.test(form.qty.trim()) ? Number(form.qty.trim()) : null
  const projected = qty === null ? null : form.type === 'in' ? product.stock + qty : product.stock - qty
  const serverError = mutation.error

  return (
    <Modal
      title={`Adjust stock · ${product.sku}`}
      onClose={onClose}
      busy={mutation.isPending}
      footer={
        <>
          <button type="button" className="button" onClick={onClose} disabled={mutation.isPending}>
            Cancel
          </button>
          <button type="submit" form="adjust-stock-form" className="button button--primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Saving…' : 'Save adjustment'}
          </button>
        </>
      }
    >
      <form id="adjust-stock-form" onSubmit={onSubmit} noValidate>
        <p className="muted">
          {product.name} · current stock <strong>{formatNumber(product.stock)}</strong>
        </p>

        <fieldset className="segmented" disabled={mutation.isPending}>
          <legend>Direction</legend>
          <label className={form.type === 'in' ? 'is-selected' : ''}>
            <input type="radio" name="type" value="in" checked={form.type === 'in'} onChange={() => update({ type: 'in' })} />
            Stock in
          </label>
          <label className={form.type === 'out' ? 'is-selected' : ''}>
            <input type="radio" name="type" value="out" checked={form.type === 'out'} onChange={() => update({ type: 'out' })} />
            Stock out
          </label>
        </fieldset>

        <Field
          label="Quantity"
          error={errors.qty}
          hint={projected !== null ? `Stock after: ${formatNumber(projected)}` : undefined}
        >
          {(props) => (
            <input
              {...props}
              inputMode="numeric"
              autoFocus
              value={form.qty}
              onChange={(e) => update({ qty: e.target.value })}
              disabled={mutation.isPending}
            />
          )}
        </Field>

        <Field label="Note (optional)" error={errors.note}>
          {(props) => (
            <input
              {...props}
              value={form.note}
              placeholder={form.type === 'in' ? 'e.g. delivery from supplier' : 'e.g. damaged goods'}
              onChange={(e) => update({ note: e.target.value })}
              disabled={mutation.isPending}
            />
          )}
        </Field>

        {serverError instanceof ApiError && serverError.isInsufficientStock ? (
          <Alert tone="error" title="Not enough stock">
            Only <strong>{formatNumber(serverError.available ?? 0)}</strong> unit(s) of {product.sku} are available.
            {serverError.available !== undefined && serverError.available > 0 && (
              <>
                {' '}
                <button type="button" className="link-button" onClick={() => update({ qty: String(serverError.available) })}>
                  Use {serverError.available}
                </button>
              </>
            )}
          </Alert>
        ) : (
          serverError && <Alert tone="error">{errorMessage(serverError)}</Alert>
        )}
      </form>
    </Modal>
  )
}
