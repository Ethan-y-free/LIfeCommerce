import type { OrderStatus, PaymentStatus } from '../api/types'

/** RFC3339 → 本地 "YYYY-MM-DD HH:mm:ss" */
export function formatDateTime(value?: string | null): string {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const pad = (n: number) => String(n).padStart(2, '0')
  return (
    `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ` +
    `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
  )
}

/** 订单状态中文文案（状态值严格照抄契约） */
export const ORDER_STATUS_TEXT: Record<OrderStatus, string> = {
  pending_payment: '待支付',
  paid: '已支付',
  shipped: '已发货',
  completed: '已完成',
  cancelled: '已取消',
}

export function orderStatusText(status: OrderStatus | string): string {
  return ORDER_STATUS_TEXT[status as OrderStatus] ?? status
}

export const ORDER_STATUS_OPTIONS: Array<{ value: OrderStatus | ''; label: string }> = [
  { value: '', label: '全部状态' },
  { value: 'pending_payment', label: '待支付' },
  { value: 'paid', label: '已支付' },
  { value: 'shipped', label: '已发货' },
  { value: 'completed', label: '已完成' },
  { value: 'cancelled', label: '已取消' },
]

/**
 * 用户端能否取消订单。
 * 契约 §5：`POST /orders/:orderNo/cancel` **仅对 `pending_payment` 生效**，其余状态返回 51003。
 * `paid → cancelled` 只能由管理端 `PUT /admin/orders/:orderNo/status` 触发（并同步退款），
 * 用户端不提供，所以这里绝不能把 `paid` 算成可取消（否则点下去必然 51003）。
 */
export function canCancelOrder(status: OrderStatus | string): boolean {
  return status === 'pending_payment'
}

/** 支付单状态中文文案（契约 §6：pending | paid | failed | refunded） */
export const PAYMENT_STATUS_TEXT: Record<PaymentStatus, string> = {
  pending: '待支付',
  paid: '已支付',
  failed: '支付失败',
  refunded: '已退款',
}

export function paymentStatusText(status: PaymentStatus | string): string {
  return PAYMENT_STATUS_TEXT[status as PaymentStatus] ?? status
}

export function canPayOrder(status: OrderStatus | string): boolean {
  return status === 'pending_payment'
}
