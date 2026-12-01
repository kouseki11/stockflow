import { NavLink, Route, Routes } from 'react-router-dom'
import { EmptyState } from './components/ui'
import { NewOrderPage } from './features/orders/NewOrderPage'
import { OrderDetailPage } from './features/orders/OrderDetailPage'
import { OrdersPage } from './features/orders/OrdersPage'
import { ProductsPage } from './features/products/ProductsPage'

export function App() {
  return (
    <div className="app">
      <header className="topbar">
        <span className="brand">StockFlow</span>
        <nav>
          <NavLink to="/" end>
            Products
          </NavLink>
          <NavLink to="/orders" end>
            Orders
          </NavLink>
          <NavLink to="/orders/new">New order</NavLink>
        </nav>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<ProductsPage />} />
          <Route path="/orders" element={<OrdersPage />} />
          <Route path="/orders/new" element={<NewOrderPage />} />
          <Route path="/orders/:id" element={<OrderDetailPage />} />
          <Route path="*" element={<EmptyState title="Page not found" />} />
        </Routes>
      </main>
    </div>
  )
}
