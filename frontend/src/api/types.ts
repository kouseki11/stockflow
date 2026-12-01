export interface Paginated<T> {
  data: T[]
  page: number
  limit: number
  total: number
}

export interface Product {
  id: number
  sku: string
  name: string
  price: number
  stock: number
  is_active: boolean
  created_at: string
  last_movement_at: string | null
}

export type ProductStatusFilter = 'all' | 'active' | 'inactive' | 'low_stock'

export interface ProductQuery {
  search: string
  status: ProductStatusFilter
  page: number
  limit: number
}

export interface CreateProductInput {
  sku: string
  name: string
  price: number
  stock?: number
  is_active?: boolean
}

export interface UpdateProductInput {
  sku: string
  name: string
  price: number
  is_active: boolean
}

export type MovementType = 'in' | 'out'

export interface Movement {
  id: number
  product_id: number
  type: MovementType
  qty: number
  note: string | null
  order_id: number | null
  created_at: string
}

export interface StockAdjustmentInput {
  type: MovementType
  qty: number
  note?: string
}

export interface StockAdjustmentResult {
  product: Product
  movement: Movement
}

export type OrderStatus = 'CREATED' | 'CANCELLED'

export interface OrderItem {
  id: number
  sku: string
  name: string
  qty: number
  unit_price: number
  subtotal: number
}

export interface Order {
  id: number
  customer: string
  status: OrderStatus
  total: number
  created_at: string
  cancelled_at: string | null
  items: OrderItem[]
}

export interface OrderSummary {
  id: number
  customer: string
  status: OrderStatus
  total: number
  item_count: number
  created_at: string
  cancelled_at: string | null
}

export interface OrderLineInput {
  sku: string
  qty: number
}

export interface CreateOrderInput {
  customer: string
  items: OrderLineInput[]
}

export interface InventorySummary {
  total_products: number
  active_products: number
  total_stock_value: number
  low_stock_count: number
  low_stock_threshold: number
}

export interface DailySales {
  date: string
  time_zone: string
  order_count: number
  cancelled_count: number
  units_sold: number
  revenue: number
}

export interface FieldError {
  field: string
  message: string
}

export interface ApiErrorBody {
  code: string
  message: string
  sku?: string
  available?: number
  details?: FieldError[]
}
