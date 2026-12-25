import type { CouponType } from '../api/types'

/**
 * 金额工具：接口全部是"分"（int64），展示统一 /100 保留两位小数。
 * 全程整数运算（floor / 取模），不使用 0.01 之类的浮点乘法，杜绝浮点误差。
 */

/** 分 → "12.30"（不带符号） */
export function formatYuan(cents: number | null | undefined): string {
  const value = Number(cents ?? 0)
  if (!Number.isFinite(value)) return '0.00'
  const negative = value < 0
  const abs = Math.abs(Math.trunc(value))
  const yuan = Math.floor(abs / 100)
  const fen = abs % 100
  return `${negative ? '-' : ''}${yuan}.${String(fen).padStart(2, '0')}`
}

/** 分 → "¥12.30" */
export function formatCents(cents: number | null | undefined): string {
  const text = formatYuan(cents)
  return text.startsWith('-') ? `-¥${text.slice(1)}` : `¥${text}`
}

/** 整数求和，避免累加时引入浮点误差。 */
export function sumCents(values: Array<number | null | undefined>): number {
  let total = 0
  for (const v of values) {
    const n = Number(v ?? 0)
    if (Number.isFinite(n)) total += Math.trunc(n)
  }
  return total
}

/**
 * 预估优惠券折扣（与后端 coupon.DiscountFor 同算法：fixed=立减 value 分，
 * percent=total*value/100，且不超过订单金额）。仅用于结算页预览，
 * 实际金额以下单接口返回的 discount_cents 为准。
 */
export function estimateDiscount(
  coupon: { type: CouponType; value: number } | null | undefined,
  totalCents: number,
): number {
  if (!coupon || totalCents <= 0) return 0
  let discount =
    coupon.type === 'percent'
      ? Math.floor((totalCents * coupon.value) / 100)
      : coupon.value
  if (discount > totalCents) discount = totalCents
  return discount < 0 ? 0 : discount
}

/** 优惠券面值文案 */
export function couponValueText(coupon: {
  type: CouponType
  value: number
}): string {
  return coupon.type === 'percent'
    ? `减 ${coupon.value}%`
    : `减 ${formatCents(coupon.value)}`
}

/** 生成下单用的 Idempotency-Key（优先 crypto.randomUUID，降级为随机 UUID v4）。 */
export function newIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0
    const v = c === 'x' ? r : (r & 0x3) | 0x8
    return v.toString(16)
  })
}
