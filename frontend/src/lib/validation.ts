import type {
  CreateOrderInput,
  CreateProductInput,
  FieldError,
  MovementType,
  StockAdjustmentInput,
} from '../api/types'

export const MAX_QTY = 1_000_000
export const MAX_PRICE = 2_147_483_647

export type ValidationResult<T, E> = { ok: true; value: T } | { ok: false; errors: E }

function sentenceCase(s: string): string {
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/** Validates a whole-number text field; returns an error message or undefined. */
export function checkInteger(raw: string, { min, max }: { min: number; max: number }): string | undefined {
  const value = raw.trim()
  if (value === '') return 'Required'
  if (!/^-?\d+$/.test(value)) return 'Must be a whole number'
  const n = Number(value)
  if (n < min) return min === 1 ? 'Must be greater than 0' : `Must be at least ${min}`
  if (n > max) return `Must be at most ${max.toLocaleString('en-US')}`
  return undefined
}

export interface StockAdjustmentForm {
  type: MovementType
  qty: string
  note: string
}

export type StockAdjustmentErrors = Partial<Record<'qty' | 'note', string>>

export function validateStockAdjustment(
  form: StockAdjustmentForm,
): ValidationResult<StockAdjustmentInput, StockAdjustmentErrors> {
  const errors: StockAdjustmentErrors = {}
  const qtyError = checkInteger(form.qty, { min: 1, max: MAX_QTY })
  if (qtyError) errors.qty = qtyError
  const note = form.note.trim()
  if (note.length > 500) errors.note = 'Must be at most 500 characters'
  if (Object.keys(errors).length > 0) return { ok: false, errors }
  return { ok: true, value: { type: form.type, qty: Number(form.qty.trim()), ...(note ? { note } : {}) } }
}

export interface ProductForm {
  sku: string
  name: string
  price: string
  stock: string
  isActive: boolean
}

export type ProductFormErrors = Partial<Record<'sku' | 'name' | 'price' | 'stock', string>>

export function validateProductForm(
  form: ProductForm,
  mode: 'create' | 'edit',
): ValidationResult<CreateProductInput, ProductFormErrors> {
  const errors: ProductFormErrors = {}
  const sku = form.sku.trim()
  const name = form.name.trim()
  if (!sku) errors.sku = 'Required'
  else if (sku.length > 64) errors.sku = 'Must be at most 64 characters'
  if (!name) errors.name = 'Required'
  else if (name.length > 200) errors.name = 'Must be at most 200 characters'
  const priceError = checkInteger(form.price, { min: 0, max: MAX_PRICE })
  if (priceError) errors.price = priceError
  const hasStock = mode === 'create' && form.stock.trim() !== ''
  if (hasStock) {
    const stockError = checkInteger(form.stock, { min: 0, max: MAX_QTY })
    if (stockError) errors.stock = stockError
  }
  if (Object.keys(errors).length > 0) return { ok: false, errors }
  return {
    ok: true,
    value: {
      sku,
      name,
      price: Number(form.price.trim()),
      is_active: form.isActive,
      ...(hasStock ? { stock: Number(form.stock.trim()) } : {}),
    },
  }
}

export function productErrorsFromServer(details: FieldError[]): ProductFormErrors {
  const errors: ProductFormErrors = {}
  for (const d of details) {
    if (d.field === 'sku' || d.field === 'name' || d.field === 'price' || d.field === 'stock') {
      errors[d.field] = sentenceCase(d.message)
    }
  }
  return errors
}

export interface OrderLineDraft {
  key: string
  sku: string
  qty: string
}

export interface OrderDraft {
  customer: string
  lines: OrderLineDraft[]
}

export interface OrderDraftErrors {
  customer?: string
  items?: string
  lines: Record<string, { sku?: string; qty?: string }>
}

export function hasOrderErrors(e: OrderDraftErrors): boolean {
  return Boolean(e.customer || e.items || Object.keys(e.lines).length > 0)
}

export function validateOrderDraft(draft: OrderDraft): ValidationResult<CreateOrderInput, OrderDraftErrors> {
  const errors: OrderDraftErrors = { lines: {} }
  const customer = draft.customer.trim()
  if (!customer) errors.customer = 'Required'
  else if (customer.length > 200) errors.customer = 'Must be at most 200 characters'
  if (draft.lines.length === 0) errors.items = 'Add at least one item'

  const seen = new Map<string, number>()
  draft.lines.forEach((line, i) => {
    const lineErrors: { sku?: string; qty?: string } = {}
    const sku = line.sku.trim()
    if (!sku) {
      lineErrors.sku = 'Required'
    } else if (seen.has(sku)) {
      lineErrors.sku = `Already in line ${(seen.get(sku) ?? 0) + 1}`
    } else {
      seen.set(sku, i)
    }
    const qtyError = checkInteger(line.qty, { min: 1, max: MAX_QTY })
    if (qtyError) lineErrors.qty = qtyError
    if (lineErrors.sku || lineErrors.qty) errors.lines[line.key] = lineErrors
  })

  if (hasOrderErrors(errors)) return { ok: false, errors }
  return {
    ok: true,
    value: {
      customer,
      items: draft.lines.map((l) => ({ sku: l.sku.trim(), qty: Number(l.qty.trim()) })),
    },
  }
}

const itemFieldPattern = /^items\[(\d+)\]\.(sku|qty)$/

/**
 * Maps the server's 400 details (e.g. "items[1].sku") back onto the draft
 * lines. lineKeys must be in the order the items were submitted.
 */
export function orderErrorsFromServer(details: FieldError[], lineKeys: string[]): OrderDraftErrors {
  const errors: OrderDraftErrors = { lines: {} }
  const general: string[] = []
  for (const d of details) {
    const message = sentenceCase(d.message)
    const match = itemFieldPattern.exec(d.field)
    const key = match ? lineKeys[Number(match[1])] : undefined
    if (match && key !== undefined) {
      const field = match[2] as 'sku' | 'qty'
      errors.lines[key] = { ...errors.lines[key], [field]: message }
    } else if (d.field === 'customer') {
      errors.customer = message
    } else {
      general.push(d.field === 'items' ? message : `${d.field}: ${d.message}`)
    }
  }
  if (general.length > 0) errors.items = general.join('. ')
  return errors
}
