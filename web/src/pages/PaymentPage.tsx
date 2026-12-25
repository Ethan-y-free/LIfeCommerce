import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { errorMessage } from '../api/client'
import { orderApi } from '../api/orders'
import { paymentApi } from '../api/payments'
import type { Order, Payment, PaymentCreateResult } from '../api/types'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import StatusBadge from '../components/StatusBadge'
import SuccessAlert from '../components/SuccessAlert'
import { formatDateTime, paymentStatusText } from '../utils/format'
import { formatCents } from '../utils/money'

const POLL_INTERVAL_MS = 2000

export default function PaymentPage() {
  const { orderNo } = useParams<{ orderNo: string }>()

  const [order, setOrder] = useState<Order | null>(null)
  const [payment, setPayment] = useState<PaymentCreateResult | null>(null)
  const [paymentDetail, setPaymentDetail] = useState<Payment | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [pollError, setPollError] = useState<string | null>(null)
  const [autoPoll, setAutoPoll] = useState(true)
  const [lastCheckedAt, setLastCheckedAt] = useState<string>('')
  const [reloadKey, setReloadKey] = useState(0)

  const paymentNo = payment?.payment_no ?? ''

  // 首次进入：拉订单 → 若待支付则创建支付单（幂等，重复进入返回同一支付单）
  useEffect(() => {
    if (!orderNo) return
    let cancelled = false
    setLoading(true)
    setError(null)
    orderApi
      .detail(orderNo)
      .then(async (ord) => {
        if (cancelled) return
        setOrder(ord)
        if (ord.status === 'pending_payment') {
          const created = await paymentApi.create(orderNo)
          if (cancelled) return
          setPayment(created)
          const detail = await paymentApi.detail(created.payment_no)
          if (cancelled) return
          setPaymentDetail(detail)
        }
        if (!cancelled) setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '支付信息加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [orderNo, reloadKey])

  const pollOnce = useCallback(async () => {
    if (!orderNo) return
    try {
      const ord = await orderApi.detail(orderNo)
      setOrder(ord)
      if (paymentNo) {
        const detail = await paymentApi.detail(paymentNo)
        setPaymentDetail(detail)
      }
      setPollError(null)
      setLastCheckedAt(new Date().toLocaleTimeString())
    } catch (err) {
      setPollError(errorMessage(err, '查询订单状态失败'))
    }
  }, [orderNo, paymentNo])

  // 待支付时轮询订单状态（mockpay 触发回调后这里会变成 paid）
  useEffect(() => {
    if (!autoPoll || !order || order.status !== 'pending_payment') return
    const timer = window.setInterval(() => {
      void pollOnce()
    }, POLL_INTERVAL_MS)
    return () => window.clearInterval(timer)
  }, [autoPoll, order, pollOnce])

  if (loading) return <Loading text="创建支付单…" />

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

  const paid = order.status !== 'pending_payment' && order.status !== 'cancelled'
  const amountCents = payment?.amount_cents ?? order.pay_amount_cents
  const paymentStatus = paymentDetail?.status ?? payment?.status
  const refunded = paymentStatus === 'refunded'
  const mockpayCmd = payment
    ? `docker compose exec app /app/mockpay -order-no ${payment.order_no} -payment-no ${payment.payment_no} -amount ${payment.amount_cents}`
    : ''
  const callbackURL =
    typeof window !== 'undefined'
      ? `${window.location.origin}/api/v1/payments/callback/mock`
      : 'http://localhost:8080/api/v1/payments/callback/mock'
  const curlCmd = `curl -X POST ${callbackURL} \\
  -H "Content-Type: application/json" \\
  -H "X-Pay-Signature: <mockpay 输出的第二行>" \\
  -d '<mockpay 输出的第一行 JSON>'`

  return (
    <div className="space-y-5">
      <div>
        <Link
          to={`/orders/${order.order_no}`}
          className="text-sm text-slate-600 hover:underline"
        >
          ← 返回订单详情
        </Link>
        <h1 className="mt-2 text-xl font-bold text-slate-900">支付演示</h1>
      </div>

      {/* 订单状态 */}
      <section className="rounded-lg border border-slate-200 bg-white p-5">
        <div className="flex flex-wrap items-center gap-3">
          <span className="text-sm text-slate-500">订单</span>
          <span className="font-mono text-sm font-medium text-slate-800">
            {order.order_no}
          </span>
          <StatusBadge status={order.status} />
          <button
            type="button"
            onClick={() => void pollOnce()}
            className="ml-auto rounded border border-slate-300 px-3 py-1 text-sm text-slate-600 hover:bg-slate-100"
          >
            立即刷新
          </button>
        </div>

        <div className="mt-3 flex flex-wrap items-center gap-4 text-sm text-slate-600">
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={autoPoll}
              onChange={(e) => setAutoPoll(e.target.checked)}
            />
            自动轮询（每 {POLL_INTERVAL_MS / 1000} 秒）
          </label>
          {lastCheckedAt && (
            <span className="text-xs text-slate-400">
              最近检查：{lastCheckedAt}
            </span>
          )}
        </div>

        {pollError && (
          <div className="mt-3">
            <ErrorAlert message={pollError} />
          </div>
        )}

        {paid && (
          <div className="mt-4 space-y-2">
            <SuccessAlert
              message={`支付成功，订单状态已变为 ${order.status}（paid_at: ${formatDateTime(order.paid_at)}）`}
            />
            <Link
              to={`/orders/${order.order_no}`}
              className="inline-block text-sm text-slate-700 underline"
            >
              查看订单详情 →
            </Link>
          </div>
        )}

        {order.status === 'cancelled' && (
          <p className="mt-4 text-sm text-red-600">
            {refunded
              ? `该订单已取消，支付单已退款（退款时间 ${formatDateTime(paymentDetail?.refunded_at)}）。`
              : '该订单已取消，无需支付。'}
          </p>
        )}
      </section>

      {/* 支付单 */}
      {payment && (
        <section className="rounded-lg border border-slate-200 bg-white p-5">
          <h2 className="mb-3 font-medium text-slate-800">支付单</h2>
          <dl className="grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
            <div className="flex gap-2">
              <dt className="w-24 text-slate-500">支付单号</dt>
              <dd className="font-mono text-slate-800">{payment.payment_no}</dd>
            </div>
            <div className="flex gap-2">
              <dt className="w-24 text-slate-500">金额</dt>
              <dd className="font-bold text-red-600">{formatCents(amountCents)}</dd>
            </div>
            <div className="flex gap-2">
              <dt className="w-24 text-slate-500">支付状态</dt>
              <dd className="text-slate-800">
                {paymentStatus ? paymentStatusText(paymentStatus) : '-'}
              </dd>
            </div>
            <div className="flex gap-2">
              <dt className="w-24 text-slate-500">支付时间</dt>
              <dd className="text-slate-800">
                {formatDateTime(paymentDetail?.paid_at)}
              </dd>
            </div>
            {refunded && (
              <div className="flex gap-2">
                <dt className="w-24 text-slate-500">退款时间</dt>
                <dd className="text-slate-800">
                  {formatDateTime(paymentDetail?.refunded_at)}
                </dd>
              </div>
            )}
            <div className="flex gap-2 sm:col-span-2">
              <dt className="w-24 shrink-0 text-slate-500">pay_url</dt>
              <dd className="break-all font-mono text-xs text-slate-700">
                {payment.pay_url}
              </dd>
            </div>
          </dl>
          {refunded && (
            <p className="mt-3 text-sm text-red-600">
              该支付单已退款（退款时间 {formatDateTime(paymentDetail?.refunded_at)}
              ），由管理端取消已支付订单触发。
            </p>
          )}
          <p className="mt-3 text-xs text-slate-400">
            pay_url 是 mock 支付地址（mock://pay?...），没有真实收银台；请用下面的
            mockpay 触发回调。
          </p>
        </section>
      )}

      {/* mockpay 指引 */}
      {payment && order.status === 'pending_payment' && (
        <section className="rounded-lg border border-slate-200 bg-white p-5">
          <h2 className="mb-2 font-medium text-slate-800">
            模拟支付成功
          </h2>
          <ol className="list-decimal space-y-3 pl-5 text-sm text-slate-600">
            <li>
              在项目根目录执行（需与后端相同的 JWT_SECRET，默认{' '}
              <code className="rounded bg-slate-100 px-1">dev-secret-change-me</code>
              ），命令会生成签名并直接请求回调接口：
              <pre className="mt-2 overflow-x-auto rounded bg-slate-900 p-3 text-xs text-slate-100">
                {mockpayCmd}
              </pre>
            </li>
            <li>
              回调成功后本页轮询会自动看到订单状态从{' '}
              <code className="rounded bg-slate-100 px-1">pending_payment</code> 变为{' '}
              <code className="rounded bg-slate-100 px-1">paid</code>。
            </li>
            <li>
              如需手动发送回调，可加{' '}
              <code className="rounded bg-slate-100 px-1">-send=false</code>{' '}
              打印 body 和签名后自行调用：
              <pre className="mt-2 overflow-x-auto rounded bg-slate-900 p-3 text-xs text-slate-100">
                {curlCmd}
              </pre>
            </li>
          </ol>
        </section>
      )}
    </div>
  )
}
