import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { cartApi } from '../api/cart'
import { errorMessage } from '../api/client'
import type { Cart } from '../api/types'
import EmptyState from '../components/EmptyState'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import ProductImage from '../components/ProductImage'
import { useCartStore } from '../stores/cart'
import { formatCents, sumCents } from '../utils/money'

export default function CartPage() {
  const navigate = useNavigate()
  const cart = useCartStore((s) => s.cart)
  const setCart = useCartStore((s) => s.setCart)

  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [busyProductId, setBusyProductId] = useState<number | null>(null)
  const [clearing, setClearing] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    cartApi
      .get()
      .then((res: Cart) => {
        if (cancelled) return
        setCart(res)
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '购物车加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [setCart, reloadKey])

  async function changeQuantity(productId: number, quantity: number) {
    setBusyProductId(productId)
    setError(null)
    try {
      const next = await cartApi.updateItem(productId, Math.max(0, quantity))
      setCart(next)
    } catch (err) {
      setError(errorMessage(err, '修改数量失败'))
    } finally {
      setBusyProductId(null)
    }
  }

  async function removeItem(productId: number) {
    setBusyProductId(productId)
    setError(null)
    try {
      const next = await cartApi.removeItem(productId)
      setCart(next)
    } catch (err) {
      setError(errorMessage(err, '删除失败'))
    } finally {
      setBusyProductId(null)
    }
  }

  async function clearCart() {
    setClearing(true)
    setError(null)
    try {
      await cartApi.clear()
      setCart({ items: [], total_quantity: 0, total_amount_cents: 0 })
    } catch (err) {
      setError(errorMessage(err, '清空购物车失败'))
    } finally {
      setClearing(false)
    }
  }

  const items = cart.items ?? []
  const availableItems = items.filter((item) => item.available)
  const unavailableCount = items.length - availableItems.length
  const availableAmount = sumCents(availableItems.map((i) => i.amount_cents))

  if (loading) return <Loading text="加载购物车…" />

  return (
    <div>
      <h1 className="mb-4 text-xl font-bold text-slate-900">购物车</h1>

      {error && (
        <div className="mb-4">
          <ErrorAlert message={error} onRetry={() => setReloadKey((k) => k + 1)} />
        </div>
      )}

      {items.length === 0 ? (
        <EmptyState
          title="购物车是空的"
          description="去商品列表挑点东西吧"
          action={
            <Link
              to="/products"
              className="rounded bg-slate-900 px-4 py-2 text-sm text-white hover:bg-slate-700"
            >
              去逛逛
            </Link>
          }
        />
      ) : (
        <>
          <div className="overflow-hidden rounded-lg border border-slate-200 bg-white">
            <table className="w-full text-sm">
              <thead className="bg-slate-50 text-left text-slate-500">
                <tr>
                  <th className="px-4 py-2 font-medium">商品</th>
                  <th className="px-4 py-2 font-medium">单价</th>
                  <th className="px-4 py-2 font-medium">数量</th>
                  <th className="px-4 py-2 font-medium">小计</th>
                  <th className="px-4 py-2 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {items.map((item) => {
                  const busy = busyProductId === item.product_id
                  return (
                    <tr key={item.product_id} className="align-middle">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-3">
                          <ProductImage
                            src={item.image_url}
                            alt={item.name}
                            className="h-12 w-12 shrink-0"
                          />
                          <div>
                            <Link
                              to={`/products/${item.product_id}`}
                              className="font-medium text-slate-800 hover:underline"
                            >
                              {item.name}
                            </Link>
                            {!item.available && (
                              <p className="text-xs text-red-600">
                                不可用（库存 {item.stock} / 状态 {item.status}）
                              </p>
                            )}
                          </div>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-slate-600">
                        {formatCents(item.price_cents)}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1">
                          <button
                            type="button"
                            disabled={busy}
                            onClick={() =>
                              changeQuantity(item.product_id, item.quantity - 1)
                            }
                            className="h-7 w-7 rounded border border-slate-300 text-slate-600 hover:bg-slate-100 disabled:opacity-40"
                          >
                            -
                          </button>
                          <span className="w-10 text-center">{item.quantity}</span>
                          <button
                            type="button"
                            disabled={busy || item.quantity >= 99}
                            onClick={() =>
                              changeQuantity(item.product_id, item.quantity + 1)
                            }
                            className="h-7 w-7 rounded border border-slate-300 text-slate-600 hover:bg-slate-100 disabled:opacity-40"
                          >
                            +
                          </button>
                        </div>
                      </td>
                      <td className="px-4 py-3 font-medium text-slate-800">
                        {formatCents(item.amount_cents)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => removeItem(item.product_id)}
                          className="text-red-600 hover:underline disabled:opacity-40"
                        >
                          删除
                        </button>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>

          {unavailableCount > 0 && (
            <p className="mt-3 text-sm text-amber-700">
              有 {unavailableCount} 件商品不可用，结算时会被自动排除。
            </p>
          )}

          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-200 bg-white p-4">
            <button
              type="button"
              onClick={clearCart}
              disabled={clearing}
              className="rounded border border-slate-300 px-3 py-1.5 text-sm text-slate-600 hover:bg-slate-100 disabled:opacity-50"
            >
              {clearing ? '清空中…' : '清空购物车'}
            </button>

            <div className="flex items-center gap-4">
              <span className="text-sm text-slate-600">
                可结算 {availableItems.length} 件，合计
                <strong className="ml-1 text-lg text-red-600">
                  {formatCents(availableAmount)}
                </strong>
              </span>
              <button
                type="button"
                disabled={availableItems.length === 0}
                onClick={() => navigate('/checkout')}
                className="rounded bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-50"
              >
                去结算
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  )
}
