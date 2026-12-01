import type {
  ApiErrorBody,
  CreateOrderInput,
  CreateProductInput,
  DailySales,
  FieldError,
  InventorySummary,
  Movement,
  Order,
  OrderSummary,
  Paginated,
  Product,
  ProductQuery,
  StockAdjustmentInput,
  StockAdjustmentResult,
  UpdateProductInput,
} from './types'

export class ApiError extends Error {
  readonly status: number
  readonly code: string
  readonly sku: string | undefined
  readonly available: number | undefined
  readonly details: FieldError[]

  constructor(status: number, body: ApiErrorBody) {
    super(body.message)
    this.name = 'ApiError'
    this.status = status
    this.code = body.code
    this.sku = body.sku
    this.available = body.available
    this.details = body.details ?? []
  }

  get isInsufficientStock(): boolean {
    return this.code === 'INSUFFICIENT_STOCK'
  }

  get isNetworkError(): boolean {
    return this.status === 0
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function parseFieldErrors(value: unknown): FieldError[] | undefined {
  if (!Array.isArray(value)) return undefined
  return value.filter(
    (d): d is FieldError => isRecord(d) && typeof d.field === 'string' && typeof d.message === 'string',
  )
}

// Turns whatever the server sent back on a non-2xx response into an ApiError.
// Proxies and crashes can return HTML or nothing, so the envelope is checked
// rather than trusted.
export function toApiError(status: number, payload: unknown): ApiError {
  const envelope = isRecord(payload) ? payload.error : undefined
  if (isRecord(envelope) && typeof envelope.code === 'string') {
    return new ApiError(status, {
      code: envelope.code,
      message: typeof envelope.message === 'string' ? envelope.message : envelope.code,
      sku: typeof envelope.sku === 'string' ? envelope.sku : undefined,
      available: typeof envelope.available === 'number' ? envelope.available : undefined,
      details: parseFieldErrors(envelope.details),
    })
  }
  if (status >= 502 && status <= 504) {
    return new ApiError(status, {
      code: 'SERVER_UNAVAILABLE',
      message: `The API server is unavailable (status ${status}). Check that the backend is running.`,
    })
  }
  return new ApiError(status, {
    code: 'UNEXPECTED_RESPONSE',
    message: `Server responded with status ${status}`,
  })
}

type QueryValue = string | number | undefined

export function buildQuery(params: Record<string, QueryValue>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === '') continue
    search.set(key, String(value))
  }
  const qs = search.toString()
  return qs ? `?${qs}` : ''
}

interface RequestOptions {
  query?: Record<string, QueryValue>
  body?: unknown
  headers?: Record<string, string>
  signal?: AbortSignal
}

async function request<T>(method: string, path: string, options: RequestOptions = {}): Promise<T> {
  const url = path + (options.query ? buildQuery(options.query) : '')
  const headers: Record<string, string> = { Accept: 'application/json', ...options.headers }
  if (options.body !== undefined) headers['Content-Type'] = 'application/json'

  let res: Response
  try {
    res = await fetch(url, {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      signal: options.signal,
    })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') throw err
    throw new ApiError(0, { code: 'NETWORK_ERROR', message: 'Cannot reach the server. Check that the backend is running.' })
  }

  if (res.status === 204) return undefined as T

  const text = await res.text()
  let payload: unknown = undefined
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = undefined
    }
  }
  if (!res.ok) throw toApiError(res.status, payload)
  return payload as T
}

const id = (n: number) => encodeURIComponent(String(n))

export const api = {
  listProducts: (q: ProductQuery, signal?: AbortSignal) =>
    request<Paginated<Product>>('GET', '/api/products', {
      query: { search: q.search.trim(), status: q.status === 'all' ? undefined : q.status, page: q.page, limit: q.limit },
      signal,
    }),
  createProduct: (input: CreateProductInput) => request<Product>('POST', '/api/products', { body: input }),
  updateProduct: (productId: number, input: UpdateProductInput) =>
    request<Product>('PUT', `/api/products/${id(productId)}`, { body: input }),
  deleteProduct: (productId: number) => request<void>('DELETE', `/api/products/${id(productId)}`),
  adjustStock: (productId: number, input: StockAdjustmentInput) =>
    request<StockAdjustmentResult>('POST', `/api/products/${id(productId)}/stock`, { body: input }),
  listMovements: (productId: number, signal?: AbortSignal) =>
    request<{ data: Movement[] }>('GET', `/api/products/${id(productId)}/movements`, { signal }),

  listOrders: (page: number, limit: number, signal?: AbortSignal) =>
    request<Paginated<OrderSummary>>('GET', '/api/orders', { query: { page, limit }, signal }),
  getOrder: (orderId: number, signal?: AbortSignal) => request<Order>('GET', `/api/orders/${id(orderId)}`, { signal }),
  createOrder: (input: CreateOrderInput, idempotencyKey: string) =>
    request<Order>('POST', '/api/orders', { body: input, headers: { 'Idempotency-Key': idempotencyKey } }),
  cancelOrder: (orderId: number) => request<Order>('POST', `/api/orders/${id(orderId)}/cancel`),

  summary: (signal?: AbortSignal) => request<InventorySummary>('GET', '/api/reports/summary', { signal }),
  dailySales: (date: string | undefined, signal?: AbortSignal) =>
    request<DailySales>('GET', '/api/reports/daily-sales', { query: { date }, signal }),
}
