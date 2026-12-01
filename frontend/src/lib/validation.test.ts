import { describe, expect, it } from 'vitest'
import {
  checkInteger,
  orderErrorsFromServer,
  validateOrderDraft,
  validateProductForm,
  validateStockAdjustment,
} from './validation'

describe('checkInteger', () => {
  const positive = { min: 1, max: 100 }

  it.each([
    ['', 'Required'],
    ['  ', 'Required'],
    ['1.5', 'Must be a whole number'],
    ['abc', 'Must be a whole number'],
    ['1e3', 'Must be a whole number'],
    ['0', 'Must be greater than 0'],
    ['-4', 'Must be greater than 0'],
    ['101', 'Must be at most 100'],
  ])('rejects %j with %s', (raw, message) => {
    expect(checkInteger(raw, positive)).toBe(message)
  })

  it('accepts whole numbers in range, ignoring surrounding spaces', () => {
    expect(checkInteger(' 42 ', positive)).toBeUndefined()
  })
})

describe('validateStockAdjustment', () => {
  it('builds the request body and drops an empty note', () => {
    expect(validateStockAdjustment({ type: 'out', qty: '3', note: '   ' })).toEqual({
      ok: true,
      value: { type: 'out', qty: 3 },
    })
  })

  it('keeps a trimmed note', () => {
    const result = validateStockAdjustment({ type: 'in', qty: '10', note: ' restock ' })
    expect(result).toEqual({ ok: true, value: { type: 'in', qty: 10, note: 'restock' } })
  })

  it('rejects zero quantity', () => {
    expect(validateStockAdjustment({ type: 'in', qty: '0', note: '' })).toEqual({
      ok: false,
      errors: { qty: 'Must be greater than 0' },
    })
  })
})

describe('validateProductForm', () => {
  const valid = { sku: ' ABC-1 ', name: ' Kopi ', price: '15000', stock: '', isActive: true }

  it('trims text fields and omits empty initial stock', () => {
    expect(validateProductForm(valid, 'create')).toEqual({
      ok: true,
      value: { sku: 'ABC-1', name: 'Kopi', price: 15000, is_active: true },
    })
  })

  it('allows price 0 but not negative', () => {
    expect(validateProductForm({ ...valid, price: '0' }, 'create').ok).toBe(true)
    expect(validateProductForm({ ...valid, price: '-1' }, 'create')).toEqual({
      ok: false,
      errors: { price: 'Must be at least 0' },
    })
  })

  it('ignores the stock field when editing', () => {
    const result = validateProductForm({ ...valid, stock: 'junk' }, 'edit')
    expect(result.ok).toBe(true)
  })

  it('reports every missing field at once', () => {
    const result = validateProductForm({ sku: '', name: '', price: '', stock: '', isActive: true }, 'create')
    expect(result).toEqual({ ok: false, errors: { sku: 'Required', name: 'Required', price: 'Required' } })
  })
})

describe('validateOrderDraft', () => {
  it('returns the request body for a valid draft', () => {
    const result = validateOrderDraft({
      customer: ' Toko Maju ',
      lines: [
        { key: 'a', sku: 'BRS-1 ', qty: '2' },
        { key: 'b', sku: 'GUL-1', qty: '10' },
      ],
    })
    expect(result).toEqual({
      ok: true,
      value: {
        customer: 'Toko Maju',
        items: [
          { sku: 'BRS-1', qty: 2 },
          { sku: 'GUL-1', qty: 10 },
        ],
      },
    })
  })

  it('flags empty items, missing customer, bad qty and duplicate skus per line', () => {
    expect(validateOrderDraft({ customer: '', lines: [] })).toEqual({
      ok: false,
      errors: { customer: 'Required', items: 'Add at least one item', lines: {} },
    })

    const result = validateOrderDraft({
      customer: 'Toko',
      lines: [
        { key: 'a', sku: 'X', qty: '1' },
        { key: 'b', sku: 'X', qty: '0' },
        { key: 'c', sku: '', qty: '2' },
      ],
    })
    expect(result).toEqual({
      ok: false,
      errors: {
        lines: {
          b: { sku: 'Already in line 1', qty: 'Must be greater than 0' },
          c: { sku: 'Required' },
        },
      },
    })
  })
})

describe('orderErrorsFromServer', () => {
  it('maps indexed item errors back to line keys', () => {
    const errors = orderErrorsFromServer(
      [
        { field: 'customer', message: 'is required' },
        { field: 'items[1].sku', message: 'unknown sku "NOPE"' },
        { field: 'items[0].qty', message: 'must be greater than 0' },
        { field: 'items', message: 'order total exceeds the maximum' },
      ],
      ['first', 'second'],
    )
    expect(errors).toEqual({
      customer: 'Is required',
      items: 'Order total exceeds the maximum',
      lines: {
        first: { qty: 'Must be greater than 0' },
        second: { sku: 'Unknown sku "NOPE"' },
      },
    })
  })

  it('keeps errors for unknown indexes visible instead of dropping them', () => {
    const errors = orderErrorsFromServer([{ field: 'items[5].sku', message: 'bad' }], ['only'])
    expect(errors.items).toBe('items[5].sku: bad')
  })
})
