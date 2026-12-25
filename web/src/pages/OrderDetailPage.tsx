import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { errorMessage } from '../api/client'
import { orderApi } from '../api/orders'
import type { Order } from '../api/types'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import StatusBadge from '../components/StatusBadge'
import {
  canCancelOrder,
  canPayOrder,
  formatDateTime,
} from '../utils/format'
import { formatCents } from '../utils/money'

export default function OrderDetailPage() {
  const { orderNo } = useParams<{ orderNo: string }>()
  const [order, setOrder] = useState<Order | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [cancelling, setCancelling] = useState(false)
  const [reloadKey, setReloadKey] = useState(0)

  useEffect(() => {
    if (!orderNo) return
    let cancelled = false
    setLoading(true)
    setError(null)
    orderApi
      .detail(orderNo)
      .then((res) => {
        if (cancelled) return
        setOrder(res)
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '订单加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [orderNo, reloadKey])

  async function handleCancel() {
    if (!order) return
    if (!window.confirm(`确认取消订单 ${order.order_no}？库存与优惠券会回退。`)) {
      return
    }
    setCancelling(true)
    setActionError(null)
    try {
      const updated = await orderApi.cancel(order.order_no)
      setOrder(updated)
    } catch (err) {
      setActionError(errorMessage(err, '取消订单失败'))
    } finally {
      setCancelling(false)
    }
  }

  if (loading) return <Loading text="加载订单…" />

  if (error || !order) {
    return (
      <div className="space-y-4">
        <ErrorAlert
          message={error || '订单不存在'}
          onRetry={() => setReloadKey((k) => k + 1)}
        />
        <Link to="/orders" className="text-sm text-slate-600 hover:underline">
          ← 返回订单列表
        </Link>
      </div>
    )
  }

  return (
    <div>
      <Link to="/orders" className="text-sm text-slate-600 hover:underline">
        ← 返回订单列表
      </Link>

      <div className="mt-4 rounded-lg border border-slate-200 bg-white p-5">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="font-mono text-lg font-bold text-slate-900">
            {order.order_no}
          </h1>
          <StatusBadge status={order.status} />
        </div>

        <dl className="mt-4 grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
          <div className="flex gap-2">
            <dt className="w-24 text-slate-500">下单时间</dt>
            <dd className="text-slate-800">{formatDateTime(order.created_at)}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-24 text-slate-500">支付时间</dt>
            <dd className="text-slate-800">{formatDateTime(order.paid_at)}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-24 text-slate-500">超时时间</dt>
            <dd className="text-slate-800">{formatDateTime(order.expires_at)}</dd>
          </div>
          <div className="flex gap-2">
            <dt className="w-24 text-slate-500">优惠券</dt>
            <dd className="text-slate-800">
              {order.coupon_id ? `#${order.coupon_id}` : '未使用'}
            </dd>
          </div>
          {order.remark && (
            <div className="flex gap-2 sm:col-span-2">
              <dt className="w-24 text-slate-500">备注</dt>
              <dd className="text-slate-800">{order.remark}</dd>
            </div>
          )}
        </dl>

        <div className="mt-5 overflow-hidden rounded border border-slate-100">
          <table className="w-full text-sm">
            <thead className="bg-slate-50 text-left text-slate-500">
              <tr>
                <th className="px-3 py-2 font-medium">商品</th>
                <th className="px-3 py-2 font-medium">单价</th>
                <th className="px-3 py-2 font-medium">数量</th>
                <th className="px-3 py-2 font-medium">小计</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {(order.items ?? []).map((item) => (
                <tr key={`${order.order_no}-${item.product_id}`}>
                  <td className="px-3 py-2">
                    <Link
                      to={`/products/${item.product_id}`}
                      className="text-slate-800 hover:underline"
                    >
                      {item.product_name}
                    </Link>
                  </td>
                  <td className="px-3 py-2 text-slate-600">
                    {formatCents(item.price_cents)}
                  </td>
                  <td className="px-3 py-2 text-slate-600">{item.quantity}</td>
                  <td className="px-3 py-2 font-medium text-slate-800">
                    {formatCents(item.amount_cents)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <div className="mt-4 space-y-1 text-right text-sm">
          <p className="text-slate-600">
            商品总额：{formatCents(order.total_amount_cents)}
          </p>
          <p className="text-emerald-600">
            优惠：-{formatCents(order.discount_cents)}
          </p>
          <p className="text-base font-bold text-red-600">
            应付：{formatCents(order.pay_amount_cents)}
          </p>
        </div>

        {actionError && (
          <div className="mt-4">
            <ErrorAlert message={actionError} />
          </div>
        )}

        <div className="mt-5 flex items-center gap-3">
          {canPayOrder(order.status) && (
            <Link
              to={`/payments/${order.order_no}`}
              className="rounded bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-700"
            >
              去支付
            </Link>
          )}
          {canCancelOrder(order.status) && (
            <button
              type="button"
              onClick={handleCancel}
              disabled={cancelling}
              className="rounded border border-red-300 px-4 py-2 text-sm text-red-600 hover:bg-red-50 disabled:opacity-50"
            >
              {cancelling ? '取消中…' : '取消订单'}
            </button>
          )}
          {order.status === 'paid' && (
            <span className="text-sm text-slate-400">
              已支付订单不可自行取消，如需退款请联系客服
            </span>
          )}
          <button
            type="button"
            onClick={() => setReloadKey((k) => k + 1)}
            className="ml-auto rounded border border-slate-300 px-3 py-1.5 text-sm text-slate-600 hover:bg-slate-100"
          >
            刷新
          </button>
        </div>
      </div>
    </div>
  )
}
