import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api, buildQuery, toApiError } from './client'

describe('toApiError', () => {
  it('reads the insufficient stock envelope', () => {
    const err = toApiError(409, {
      error: { code: 'INSUFFICIENT_STOCK', message: 'not enough', sku: 'KOP-1', available: 0 },
    })
    expect(err).toBeInstanceOf(ApiError)
    expect(err.isInsufficientStock).toBe(true)
    expect(err.sku).toBe('KOP-1')
    expect(err.available).toBe(0)
  })

  it('keeps well-formed validation details and drops malformed ones', () => {
    const err = toApiError(400, {
      error: {
        code: 'VALIDATION_FAILED',
        message: 'bad',
        details: [{ field: 'items[0].qty', message: 'must be greater than 0' }, { field: 1 }, 'junk'],
      },
    })
    expect(err.details).toEqual([{ field: 'items[0].qty', message: 'must be greater than 0' }])
  })

  it('falls back for bodies that are not the error envelope', () => {
    const err = toApiError(500, '<html>oops</html>')
    expect(err.code).toBe('UNEXPECTED_RESPONSE')
    expect(err.message).toBe('Server responded with status 500')
  })

  it('reports gateway errors as the backend being unavailable', () => {
    expect(toApiError(502, undefined).code).toBe('SERVER_UNAVAILABLE')
  })
})

describe('buildQuery', () => {
  it('skips empty and undefined values', () => {
    expect(buildQuery({ search: 'kopi susu', status: undefined, page: 2, empty: '' })).toBe('?search=kopi+susu&page=2')
    expect(buildQuery({})).toBe('')
  })
})

describe('request', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('sends the idempotency key and parses the created order', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ id: 7, total: 5000 }), { status: 201 }),
    )
    vi.stubGlobal('fetch', fetchMock)

    const order = await api.createOrder({ customer: 'A', items: [{ sku: 'X', qty: 1 }] }, 'key-1')

    expect(order).toEqual({ id: 7, total: 5000 })
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(url).toBe('/api/orders')
    expect(init.method).toBe('POST')
    expect((init.headers as Record<string, string>)['Idempotency-Key']).toBe('key-1')
  })

  it('throws ApiError with the server envelope on 409', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { code: 'INSUFFICIENT_STOCK', message: 'no', available: 3 } }), {
          status: 409,
        }),
      ),
    )

    await expect(api.adjustStock(1, { type: 'out', qty: 5 })).rejects.toMatchObject({
      status: 409,
      code: 'INSUFFICIENT_STOCK',
      available: 3,
    })
  })

  it('turns a failed fetch into a NETWORK_ERROR', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    await expect(api.summary()).rejects.toMatchObject({ status: 0, code: 'NETWORK_ERROR' })
  })

  it('omits the status filter when it is "all"', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"data":[],"page":1,"limit":20,"total":0}'))
    vi.stubGlobal('fetch', fetchMock)
    await api.listProducts({ search: ' kopi ', status: 'all', page: 1, limit: 20 })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/products?search=kopi&page=1&limit=20')
  })
})
