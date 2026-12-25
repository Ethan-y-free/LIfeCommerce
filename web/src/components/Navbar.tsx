import { useState } from 'react'
import { Link, NavLink, useNavigate } from 'react-router-dom'
import { authApi } from '../api/auth'
import { useAuthStore } from '../stores/auth'
import { useCartStore } from '../stores/cart'

function navClass({ isActive }: { isActive: boolean }): string {
  return [
    'px-3 py-1.5 rounded text-sm font-medium',
    isActive ? 'bg-slate-900 text-white' : 'text-slate-600 hover:bg-slate-100',
  ].join(' ')
}

export default function Navbar() {
  const user = useAuthStore((s) => s.user)
  const accessToken = useAuthStore((s) => s.accessToken)
  const clear = useAuthStore((s) => s.clear)
  const totalQuantity = useCartStore((s) => s.cart.total_quantity)
  const resetCart = useCartStore((s) => s.reset)
  const navigate = useNavigate()
  const [loggingOut, setLoggingOut] = useState(false)

  async function handleLogout() {
    const { refreshToken } = useAuthStore.getState()
    setLoggingOut(true)
    try {
      if (refreshToken) await authApi.logout(refreshToken)
    } catch {
      // 登出失败也要清本地态，避免卡在"看起来还登录着"
    } finally {
      clear()
      resetCart()
      setLoggingOut(false)
      navigate('/login', { replace: true })
    }
  }

  return (
    <header className="border-b border-slate-200 bg-white">
      <div className="mx-auto flex max-w-5xl items-center gap-4 px-4 py-3">
        <Link to="/products" className="text-lg font-bold text-slate-900">
          LIfeCommerce
        </Link>

        <nav className="flex items-center gap-1">
          <NavLink to="/products" className={navClass}>
            商品
          </NavLink>
          <NavLink to="/cart" className={navClass}>
            购物车
            {totalQuantity > 0 && (
              <span className="ml-1 rounded-full bg-emerald-600 px-1.5 py-0.5 text-xs text-white">
                {totalQuantity}
              </span>
            )}
          </NavLink>
          <NavLink to="/orders" className={navClass}>
            我的订单
          </NavLink>
        </nav>

        <div className="ml-auto flex items-center gap-3 text-sm">
          {accessToken ? (
            <>
              <span className="text-slate-600">
                {user?.nickname || user?.email || '已登录'}
              </span>
              <button
                type="button"
                onClick={handleLogout}
                disabled={loggingOut}
                className="rounded border border-slate-300 px-2.5 py-1 text-slate-600 hover:bg-slate-100 disabled:opacity-50"
              >
                {loggingOut ? '退出中…' : '退出登录'}
              </button>
            </>
          ) : (
            <Link
              to="/login"
              className="rounded bg-slate-900 px-3 py-1.5 text-white hover:bg-slate-700"
            >
              登录 / 注册
            </Link>
          )}
        </div>
      </div>
    </header>
  )
}
