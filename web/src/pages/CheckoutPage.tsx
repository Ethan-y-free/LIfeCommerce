import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { cartApi } from '../api/cart'
import { errorMessage, isApiError } from '../api/client'
import { couponApi } from '../api/coupons'
import { orderApi } from '../api/orders'
import { BizCode } from '../api/types'
import type { Cart, UserCoupon } from '../api/types'
import EmptyState from '../components/EmptyState'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import SuccessAlert from '../components/SuccessAlert'
import { useCartStore } from '../stores/cart'
import {
  couponValueText,
  estimateDiscount,
  formatCents,
  newIdempotencyKey,
  sumCents,
} from '../utils/money'
import { formatDateTime } from '../utils/format'

function couponUsable(
  coupon: UserCoupon,
  subtotal: number,
  now: number,
): { usable: boolean; reason?: string } {
  if (coupon.status !== 'unused') return { usable: false, reason: '已使用' }
  const start = Date.parse(coupon.start_at)
  const end = Date.parse(coupon.end_at)
  if (!Number.isNaN(start) && now < start) return { usable: false, reason: '未到可用时间' }
  if (!Number.isNaN(end) && now > end) return { usable: false, reason: '已过期' }
  if (subtotal < coupon.min_amount_cents) {
    return {
      usable: false,
      reason: `满 ${formatCents(coupon.min_amount_cents)} 可用`,
    }
  }
  return { usable: true }
}

export default function CheckoutPage() {
  const navigate = useNavigate()
  const setCart = useCartStore((s) => s.setCart)

  const [cart, setLocalCart] = useState<Cart | null>(null)
  const [coupons, setCoupons] = useState<UserCoupon[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [submitHint, setSubmitHint] = useState<'cart' | null>(null)
  const [duplicateBlocked, setDuplicateBlocked] = useState(false)
  const [submitting, setSubmitting] = useState(false)

  const [selectedCode, setSelectedCode] = useState('')
  const [remark, setRemark] = useState('')

  const [claimCode, setClaimCode] = useState('')
  const [claiming, setClaiming] = useState(false)
  const [claimMessage, setClaimMessage] = useState<string | null>(null)
  const [claimError, setClaimError] = useState<string | null>(null)
  const [reloadKey, setReloadKey] = useState(0)

  // Idempotency-Key：同一次提交内容保持不变，内容变了才换新的 key
  const idempotencyKeyRef = useRef<string>(newIdempotencyKey())

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    Promise.all([cartApi.get(), couponApi.mine()])
      .then(([cartRes, couponRes]) => {
        if (cancelled) return
        setLocalCart(cartRes)
        setCart(cartRes)
        setCoupons(couponRes ?? [])
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '结算数据加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [setCart, reloadKey])

  const items = (cart?.items ?? []).filter((item) => item.available)
  const excludedCount = (cart?.items ?? []).length - items.length
  const subtotal = sumCents(items.map((i) => i.amount_cents))

  const now = Date.now()
  const couponStates = coupons.map((coupon) => ({
    coupon,
    ...couponUsable(coupon, subtotal, now),
  }))
  const selected = couponStates.find(
    (c) => c.usable && c.coupon.code === selectedCode,
  )
  const discount = estimateDiscount(selected?.coupon ?? null, subtotal)
  const payAmount = subtotal - discount

  const payloadSignature = useMemo(
    () =>
      JSON.stringify({
        items: items.map((i) => [i.product_id, i.quantity]),
        coupon: selected?.coupon.code ?? '',
        remark,
      }),
    [items, selected?.coupon.code, remark],
  )

  useEffect(() => {
    idempotencyKeyRef.current = newIdempotencyKey()
    // 提交内容变了（换了商品/券/备注）才解除 51004 的"处理中"锁定
    setDuplicateBlocked(false)
  }, [payloadSignature])

  async function handleClaim() {
    const code = claimCode.trim()
    if (!code) return
    setClaiming(true)
    setClaimError(null)
    setClaimMessage(null)
    try {
      const coupon = await couponApi.claim(code)
      setClaimMessage(`领取成功：${coupon.name}（${coupon.code}）`)
      setClaimCode('')
      const mine = await couponApi.mine()
      setCoupons(mine ?? [])
    } catch (err) {
      setClaimError(errorMessage(err, '领取优惠券失败'))
    } finally {
      setClaiming(false)
    }
  }

  async function handleSubmit() {
    if (items.length === 0) return
    setSubmitting(true)
    setSubmitError(null)
    setSubmitHint(null)
    try {
      const order = await orderApi.create(
        {
          items: items.map((i) => ({
            product_id: i.product_id,
            quantity: i.quantity,
          })),
          coupon_code: selected?.coupon.code,
          remark: remark.trim() || undefined,
        },
        idempotencyKeyRef.current,
      )
      // 后端下单不会清空购物车。这里**只删除本次已下单的可用商品**（DELETE /cart/items/:productID），
      // 因不可用被排除的商品留在购物车里；不用 DELETE /cart 全清。
      // 删除失败时**不覆盖**本地 store，避免与服务端不一致、导航角标失真。
      let latest: Cart | null = null
      let cleanupFailed = false
      for (const item of items) {
        try {
          latest = await cartApi.removeItem(item.product_id)
        } catch {
          cleanupFailed = true
          break
        }
      }
      if (!cleanupFailed && latest) setCart(latest)
      navigate(`/payments/${order.order_no}`, { replace: true })
    } catch (err) {
      const code = isApiError(err) ? err.code : null
      if (code === BizCode.DUPLICATE_REQUEST) {
        // 51004：同一 Idempotency-Key 仍在处理中，锁定按钮直到提交内容变化
        setDuplicateBlocked(true)
        setSubmitError('正在处理，请勿重复提交')
      } else if (
        code === BizCode.STOCK_NOT_ENOUGH ||
        code === BizCode.COUPON_UNAVAILABLE
      ) {
        setSubmitError(errorMessage(err, '提交订单失败'))
        setSubmitHint('cart')
      } else {
        setSubmitError(errorMessage(err, '提交订单失败'))
      }
    } finally {
      setSubmitting(false)
    }
  }

  if (loading) return <Loading text="加载结算信息…" />

  if (error) {
    return (
      <div className="space-y-4">
        <ErrorAlert message={error} onRetry={() => setReloadKey((k) => k + 1)} />
        <Link to="/cart" className="text-sm text-slate-600 hover:underline">
          ← 返回购物车
        </Link>
      </div>
    )
  }

  if (items.length === 0) {
    return (
      <div className="space-y-4">
        <h1 className="text-xl font-bold text-slate-900">结算</h1>
        <EmptyState
          title="没有可结算的商品"
          description="购物车为空，或商品都已下架/无货"
          action={
            <Link
              to="/products"
              className="rounded bg-slate-900 px-4 py-2 text-sm text-white hover:bg-slate-700"
            >
              去逛逛
            </Link>
          }
        />
      </div>
    )
  }

  return (
    <div>
      <h1 className="mb-4 text-xl font-bold text-slate-900">结算</h1>

      {excludedCount > 0 && (
        <p className="mb-3 rounded border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-700">
          已自动排除 {excludedCount} 件不可用商品。
        </p>
      )}

      <div className="grid grid-cols-1 gap-5 lg:grid-cols-3">
        <div className="space-y-5 lg:col-span-2">
          {/* 商品清单 */}
          <section className="rounded-lg border border-slate-200 bg-white p-4">
            <h2 className="mb-3 font-medium text-slate-800">商品清单</h2>
            <ul className="divide-y divide-slate-100 text-sm">
              {items.map((item) => (
                <li
                  key={item.product_id}
                  className="flex items-center justify-between py-2"
                >
                  <span className="text-slate-700">
                    {item.name} × {item.quantity}
                  </span>
                  <span className="font-medium text-slate-800">
                    {formatCents(item.amount_cents)}
                  </span>
                </li>
              ))}
            </ul>
          </section>

          {/* 优惠券 */}
          <section className="rounded-lg border border-slate-200 bg-white p-4">
            <h2 className="mb-3 font-medium text-slate-800">优惠券</h2>

            <div className="mb-3 flex items-center gap-2">
              <input
                type="text"
                value={claimCode}
                onChange={(e) => setClaimCode(e.target.value)}
                placeholder="输入券码领取（如 WELCOME10）"
                className="w-60 rounded border border-slate-300 px-3 py-1.5 text-sm outline-none focus:border-slate-500"
              />
              <button
                type="button"
                onClick={handleClaim}
                disabled={claiming || !claimCode.trim()}
                className="rounded border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100 disabled:opacity-50"
              >
                {claiming ? '领取中…' : '领取'}
              </button>
            </div>
            {claimError && (
              <div className="mb-3">
                <ErrorAlert message={claimError} />
              </div>
            )}
            {claimMessage && (
              <div className="mb-3">
                <SuccessAlert message={claimMessage} />
              </div>
            )}

            <div className="space-y-2 text-sm">
              <label className="flex cursor-pointer items-center gap-2 rounded border border-slate-200 px-3 py-2">
                <input
                  type="radio"
                  name="coupon"
                  checked={selectedCode === ''}
                  onChange={() => setSelectedCode('')}
                />
                <span className="text-slate-700">不使用优惠券</span>
              </label>

              {couponStates.length === 0 && (
                <p className="text-slate-400">还没有优惠券，可先领取。</p>
              )}

              {couponStates.map(({ coupon, usable, reason }) => (
                <label
                  key={coupon.user_coupon_id}
                  className={`flex items-center gap-2 rounded border px-3 py-2 ${
                    usable
                      ? 'cursor-pointer border-slate-200 hover:border-slate-400'
                      : 'cursor-not-allowed border-slate-100 bg-slate-50 text-slate-400'
                  }`}
                >
                  <input
                    type="radio"
                    name="coupon"
                    disabled={!usable}
                    checked={usable && selectedCode === coupon.code}
                    onChange={() => setSelectedCode(coupon.code)}
                  />
                  <span className="flex-1">
                    <span className="font-medium">{coupon.name}</span>
                    <span className="ml-2 text-xs text-slate-500">
                      {coupon.code} · {couponValueText(coupon)} · 满{' '}
                      {formatCents(coupon.min_amount_cents)}
                    </span>
                    <span className="block text-xs text-slate-400">
                      有效期 {formatDateTime(coupon.start_at)} ~{' '}
                      {formatDateTime(coupon.end_at)}
                    </span>
                  </span>
                  {!usable && <span className="text-xs">{reason}</span>}
                </label>
              ))}
            </div>
          </section>

          {/* 备注 */}
          <section className="rounded-lg border border-slate-200 bg-white p-4">
            <h2 className="mb-2 font-medium text-slate-800">订单备注</h2>
            <textarea
              value={remark}
              maxLength={255}
              onChange={(e) => setRemark(e.target.value)}
              placeholder="选填，最多 255 字"
              className="h-20 w-full rounded border border-slate-300 px-3 py-2 text-sm outline-none focus:border-slate-500"
            />
          </section>
        </div>

        {/* 金额汇总 */}
        <aside className="h-fit rounded-lg border border-slate-200 bg-white p-4">
          <h2 className="mb-3 font-medium text-slate-800">金额</h2>
          <dl className="space-y-2 text-sm">
            <div className="flex justify-between">
              <dt className="text-slate-500">商品合计</dt>
              <dd className="text-slate-800">{formatCents(subtotal)}</dd>
            </div>
            <div className="flex justify-between">
              <dt className="text-slate-500">优惠预估</dt>
              <dd className="text-emerald-600">-{formatCents(discount)}</dd>
            </div>
            <div className="flex justify-between border-t border-slate-100 pt-2">
              <dt className="font-medium text-slate-700">应付</dt>
              <dd className="text-lg font-bold text-red-600">
                {formatCents(payAmount)}
              </dd>
            </div>
          </dl>

          <p className="mt-2 text-xs text-slate-400">
            优惠金额为前端预估，实际以下单接口返回的 discount_cents /
            pay_amount_cents 为准。
          </p>

          {submitError && (
            <div className="mt-3">
              <ErrorAlert message={submitError} />
              {submitHint === 'cart' && (
                <Link
                  to="/cart"
                  className="mt-2 inline-block text-sm text-slate-700 underline"
                >
                  回购物车调整 →
                </Link>
              )}
            </div>
          )}

          <button
            type="button"
            onClick={handleSubmit}
            disabled={submitting || duplicateBlocked || items.length === 0}
            className="mt-4 w-full rounded bg-slate-900 py-2 text-sm font-medium text-white hover:bg-slate-700 disabled:opacity-50"
          >
            {submitting
              ? '提交中…'
              : duplicateBlocked
                ? '正在处理，请勿重复提交'
                : '提交订单'}
          </button>

          <p className="mt-2 break-all text-[11px] text-slate-400">
            Idempotency-Key: {idempotencyKeyRef.current}
          </p>

          <Link
            to="/cart"
            className="mt-3 block text-center text-sm text-slate-500 hover:underline"
          >
            ← 返回购物车
          </Link>
        </aside>
      </div>
    </div>
  )
}
