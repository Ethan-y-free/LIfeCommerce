import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { errorMessage } from '../api/client'
import { orderApi } from '../api/orders'
import type { Order, OrderStatus, Paged } from '../api/types'
import EmptyState from '../components/EmptyState'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import Pagination from '../components/Pagination'
import StatusBadge from '../components/StatusBadge'
import {
  ORDER_STATUS_OPTIONS,
  canCancelOrder,
  canPayOrder,
  formatDateTime,
} from '../utils/format'
import { formatCents } from '../utils/money'

const PAGE_SIZE = 10

export default function OrderListPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [data, setData] = useState<Paged<Order> | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [cancellingNo, setCancellingNo] = useState<string | null>(null)
  const [reloadKey, setReloadKey] = useState(0)

  const page = Math.max(1, Number(searchParams.get('page') || '1') || 1)
  const status = (searchParams.get('status') ?? '') as OrderStatus | ''

  function updateParams(patch: Record<string, string | null>, resetPage = true) {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === null || value === '') next.delete(key)
      else next.set(key, value)
    }
    if (resetPage) next.delete('page')
    setSearchParams(next)
  }

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    orderApi
      .list({ page, page_size: PAGE_SIZE, status })
      .then((res) => {
        if (cancelled) return
        setData(res)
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
  }, [page, status, reloadKey])

  async function handleCancel(orderNo: string) {
    if (!window.confirm(`确认取消订单 ${orderNo}？库存与优惠券会回退。`)) return
    setCancellingNo(orderNo)
    setError(null)
    try {
      await orderApi.cancel(orderNo)
      setReloadKey((k) => k + 1)
    } catch (err) {
      setError(errorMessage(err, '取消订单失败'))
    } finally {
      setCancellingNo(null)
    }
  }

  const items = data?.items ?? []

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <h1 className="text-xl font-bold text-slate-900">我的订单</h1>
        <select
          value={status}
          onChange={(e) => updateParams({ status: e.target.value || null })}
          className="ml-auto rounded border border-slate-300 px-2 py-1.5 text-sm"
        >
          {ORDER_STATUS_OPTIONS.map((opt) => (
            <option key={opt.label} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>
      </div>

      {error && (
        <div className="mb-4">
          <ErrorAlert message={error} onRetry={() => setReloadKey((k) => k + 1)} />
        </div>
      )}

      {loading ? (
        <Loading />
      ) : items.length === 0 ? (
        <EmptyState
          title="还没有订单"
          description="下单后可以在这里查看订单状态"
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
        <div className="space-y-3">
          {items.map((order) => (
            <div
              key={order.order_no}
              className="rounded-lg border border-slate-200 bg-white p-4"
            >
              <div className="flex flex-wrap items-center gap-3">
                <Link
                  to={`/orders/${order.order_no}`}
                  className="font-mono text-sm font-medium text-slate-800 hover:underline"
                >
                  {order.order_no}
                </Link>
                <StatusBadge status={order.status} />
                <span className="text-xs text-slate-400">
                  下单 {formatDateTime(order.created_at)}
                </span>
                <span className="ml-auto text-sm text-slate-600">
                  应付{' '}
                  <strong className="text-red-600">
                    {formatCents(order.pay_amount_cents)}
                  </strong>
                </span>
              </div>

              <ul className="mt-2 space-y-1 text-sm text-slate-600">
                {(order.items ?? []).map((item) => (
                  <li key={`${order.order_no}-${item.product_id}`}>
                    {item.product_name} × {item.quantity} ·{' '}
                    {formatCents(item.amount_cents)}
                  </li>
                ))}
              </ul>

              <div className="mt-3 flex items-center gap-3 text-sm">
                <Link
                  to={`/orders/${order.order_no}`}
                  className="text-slate-600 hover:underline"
                >
                  查看详情
                </Link>
                {canPayOrder(order.status) && (
                  <Link
                    to={`/payments/${order.order_no}`}
                    className="rounded bg-slate-900 px-3 py-1 text-white hover:bg-slate-700"
                  >
                    去支付
                  </Link>
                )}
                {canCancelOrder(order.status) && (
                  <button
                    type="button"
                    disabled={cancellingNo === order.order_no}
                    onClick={() => handleCancel(order.order_no)}
                    className="text-red-600 hover:underline disabled:opacity-50"
                  >
                    {cancellingNo === order.order_no ? '取消中…' : '取消订单'}
                  </button>
                )}
                {order.status === 'paid' && (
                  <span className="text-slate-400">
                    已支付订单不可自行取消，如需退款请联系客服
                  </span>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {data && (
        <Pagination
          page={data.page || page}
          pageSize={data.page_size || PAGE_SIZE}
          total={data.total}
          onChange={(next) => updateParams({ page: String(next) }, false)}
        />
      )}
    </div>
  )
}
