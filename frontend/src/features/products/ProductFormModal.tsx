import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState, type FormEvent } from 'react'
import { ApiError, api } from '../../api/client'
import { invalidateAfterStockChange } from '../../api/queries'
import type { CreateProductInput, Product } from '../../api/types'
import { Alert, Field, Modal } from '../../components/ui'
import { errorMessage } from '../../lib/errors'
import { useToast } from '../../components/toastContext'
import {
  productErrorsFromServer,
  validateProductForm,
  type ProductForm,
  type ProductFormErrors,
} from '../../lib/validation'

interface Props {
  product?: Product
  onClose: () => void
}

export function ProductFormModal({ product, onClose }: Props) {
  const mode = product ? 'edit' : 'create'
  const queryClient = useQueryClient()
  const toast = useToast()
  const [form, setForm] = useState<ProductForm>({
    sku: product?.sku ?? '',
    name: product?.name ?? '',
    price: product ? String(product.price) : '',
    stock: '',
    isActive: product?.is_active ?? true,
  })
  const [errors, setErrors] = useState<ProductFormErrors>({})

  const mutation = useMutation({
    mutationFn: (input: CreateProductInput) =>
      product
        ? api.updateProduct(product.id, { sku: input.sku, name: input.name, price: input.price, is_active: form.isActive })
        : api.createProduct(input),
    onSuccess: async (saved) => {
      await invalidateAfterStockChange(queryClient)
      toast(mode === 'create' ? `Product ${saved.sku} created` : `Product ${saved.sku} updated`)
      onClose()
    },
    onError: (err) => {
      if (err instanceof ApiError && err.details.length > 0) setErrors(productErrorsFromServer(err.details))
    },
  })

  const update = (patch: Partial<ProductForm>) => setForm((f) => ({ ...f, ...patch }))

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    const result = validateProductForm(form, mode)
    if (!result.ok) {
      setErrors(result.errors)
      return
    }
    setErrors({})
    mutation.mutate(result.value)
  }

  const generalError =
    mutation.error && !(mutation.error instanceof ApiError && mutation.error.details.length > 0) ? mutation.error : null

  return (
    <Modal
      title={mode === 'create' ? 'New product' : `Edit ${product?.sku}`}
      onClose={onClose}
      busy={mutation.isPending}
      footer={
        <>
          <button type="button" className="button" onClick={onClose} disabled={mutation.isPending}>
            Cancel
          </button>
          <button type="submit" form="product-form" className="button button--primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Saving...' : 'Save'}
          </button>
        </>
      }
    >
      <form id="product-form" onSubmit={onSubmit} noValidate className="form-grid">
        <Field label="SKU" error={errors.sku}>
          {(props) => (
            <input {...props} autoFocus value={form.sku} onChange={(e) => update({ sku: e.target.value })} />
          )}
        </Field>
        <Field label="Price (Rp)" error={errors.price}>
          {(props) => (
            <input {...props} inputMode="numeric" value={form.price} onChange={(e) => update({ price: e.target.value })} />
          )}
        </Field>
        <div className="form-grid__wide">
          <Field label="Name" error={errors.name}>
            {(props) => <input {...props} value={form.name} onChange={(e) => update({ name: e.target.value })} />}
          </Field>
        </div>
        {mode === 'create' ? (
          <Field label="Initial stock (optional)" error={errors.stock} hint="Recorded as a stock-in movement">
            {(props) => (
              <input {...props} inputMode="numeric" value={form.stock} onChange={(e) => update({ stock: e.target.value })} />
            )}
          </Field>
        ) : (
          <p className="muted form-grid__wide">Stock is changed through "Adjust stock" so every change is recorded.</p>
        )}
        <label className="checkbox form-grid__wide">
          <input type="checkbox" checked={form.isActive} onChange={(e) => update({ isActive: e.target.checked })} />
          Active (can be sold)
        </label>
        {generalError && (
          <div className="form-grid__wide">
            <Alert tone="error">{errorMessage(generalError)}</Alert>
          </div>
        )}
      </form>
    </Modal>
  )
}
