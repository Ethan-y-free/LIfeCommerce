import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { cartApi } from '../api/cart'
import { errorMessage } from '../api/client'
import { productApi } from '../api/products'
import type { Product } from '../api/types'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import ProductImage from '../components/ProductImage'
import SuccessAlert from '../components/SuccessAlert'
import { useAuthStore } from '../stores/auth'
import { useCartStore } from '../stores/cart'
import { formatCents } from '../utils/money'

export default function ProductDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const accessToken = useAuthStore((s) => s.accessToken)
  const setCart = useCartStore((s) => s.setCart)

  const [product, setProduct] = useState<Product | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [quantity, setQuantity] = useState(1)
  const [adding, setAdding] = useState(false)
  const [actionError, setActionError] = useState<string | null>(null)
  const [added, setAdded] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    if (!id) return
    let cancelled = false
    setLoading(true)
    setError(null)
    productApi
      .detail(id)
      .then((res) => {
        if (cancelled) return
        setProduct(res)
        setQuantity(1)
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '商品加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [id, reloadKey])

  async function handleAddToCart() {
    if (!product) return
    if (!accessToken) {
      navigate('/login', { state: { from: `/products/${product.id}` } })
      return
    }
    setAdding(true)
    setActionError(null)
    setAdded(false)
    try {
      const cart = await cartApi.addItem(product.id, quantity)
      setCart(cart)
      setAdded(true)
    } catch (err) {
      setActionError(errorMessage(err, '加入购物车失败'))
    } finally {
      setAdding(false)
    }
  }

  if (loading) return <Loading text="加载商品…" />

  if (error || !product) {
    return (
      <div className="space-y-4">
        <ErrorAlert
          message={error || '商品不存在'}
          onRetry={() => setReloadKey((k) => k + 1)}
        />
        <Link to="/products" className="text-sm text-slate-600 hover:underline">
          ← 返回商品列表
        </Link>
      </div>
    )
  }

  const maxQuantity = Math.max(1, Math.min(99, product.stock || 1))
  const offShelf = product.status !== 1
  const outOfStock = product.stock <= 0

  return (
    <div>
      <Link to="/products" className="text-sm text-slate-600 hover:underline">
        ← 返回商品列表
      </Link>

      <div className="mt-4 grid grid-cols-1 gap-6 rounded-lg border border-slate-200 bg-white p-5 md:grid-cols-2">
        <ProductImage
          src={product.image_url}
          alt={product.name}
          className="h-64 w-full"
        />

        <div>
          <h1 className="text-xl font-bold text-slate-900">{product.name}</h1>
          <p className="mt-2 text-sm text-slate-600">
            {product.description || '暂无描述'}
          </p>

          <div className="mt-4 flex items-baseline gap-3">
            <span className="text-2xl font-bold text-red-600">
              {formatCents(product.price_cents)}
            </span>
            <span className="text-xs text-slate-400">
              价格字段 price_cents = {product.price_cents} 分
            </span>
          </div>

          <p className="mt-2 text-sm text-slate-500">
            库存：{product.stock}
            {offShelf && (
              <span className="ml-2 rounded bg-slate-200 px-1.5 py-0.5 text-xs text-slate-600">
                已下架
              </span>
            )}
          </p>

          <div className="mt-5 flex items-center gap-3">
            <label className="text-sm text-slate-600" htmlFor="quantity">
              数量
            </label>
            <input
              id="quantity"
              type="number"
              min={1}
              max={maxQuantity}
              value={quantity}
              onChange={(e) => {
                const next = Number(e.target.value)
                if (!Number.isFinite(next)) return
                setQuantity(Math.min(maxQuantity, Math.max(1, Math.trunc(next))))
              }}
              className="w-20 rounded border border-slate-300 px-2 py-1.5 text-sm"
            />
            <button
              type="button"
              onClick={handleAddToCart}
              disabled={adding || offShelf || outOfStock}
              className="rounded bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-700 disabled:cursor-not-allowed disabled:opacity-50"
            >
              {adding
                ? '加入中…'
                : offShelf
                  ? '已下架'
                  : outOfStock
                    ? '无货'
                    : accessToken
                      ? '加入购物车'
                      : '登录后加购'}
            </button>
          </div>

          {actionError && (
            <div className="mt-4">
              <ErrorAlert message={actionError} />
            </div>
          )}

          {added && (
            <div className="mt-4 space-y-2">
              <SuccessAlert message="已加入购物车" />
              <Link
                to="/cart"
                className="inline-block text-sm text-slate-700 underline"
              >
                去购物车结算 →
              </Link>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
