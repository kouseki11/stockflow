import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ApiError, api } from '../../api/client'
import { invalidateAfterStockChange } from '../../api/queries'
import type { Product } from '../../api/types'
import { ConfirmDialog } from '../../components/ui'
import { errorMessage } from '../../lib/errors'
import { useToast } from '../../components/toastContext'

export function DeleteProductDialog({ product, onClose }: { product: Product; onClose: () => void }) {
  const queryClient = useQueryClient()
  const toast = useToast()

  const remove = useMutation({
    mutationFn: () => api.deleteProduct(product.id),
    onSuccess: async () => {
      await invalidateAfterStockChange(queryClient)
      toast(`Product ${product.sku} deleted`)
      onClose()
    },
  })

  const deactivate = useMutation({
    mutationFn: () =>
      api.updateProduct(product.id, { sku: product.sku, name: product.name, price: product.price, is_active: false }),
    onSuccess: async () => {
      await invalidateAfterStockChange(queryClient)
      toast(`Product ${product.sku} deactivated`)
      onClose()
    },
  })

  const hasHistory = remove.error instanceof ApiError && remove.error.code === 'PRODUCT_HAS_HISTORY'
  const error = deactivate.error ?? remove.error

  return (
    <ConfirmDialog
      title={`Delete ${product.sku}?`}
      message={
        <>
          <strong>{product.name}</strong> will be removed permanently. Products with stock history cannot be deleted.
        </>
      }
      confirmLabel="Delete"
      pendingLabel="Deleting..."
      tone="danger"
      pending={remove.isPending || deactivate.isPending}
      error={error ? errorMessage(error) : undefined}
      extraActions={
        hasHistory &&
        product.is_active && (
          <button type="button" className="button" onClick={() => deactivate.mutate()} disabled={deactivate.isPending}>
            {deactivate.isPending ? 'Deactivating...' : 'Deactivate instead'}
          </button>
        )
      }
      onConfirm={() => remove.mutate()}
      onClose={onClose}
    />
  )
}
