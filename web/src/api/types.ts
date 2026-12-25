/**
 * 与 collab/api-contract.md 一一对应的类型定义。
 * 字段名、状态值一律照抄契约，禁止改名。
 */

/** 统一响应包装：{"code":0,"message":"ok","data":...} */
export interface ApiEnvelope<T> {
  code: number
  message: string
  data: T
}

/** 契约 §0 业务码 */
export const BizCode = {
  OK: 0,
  BAD_PARAM: 40001,
  UNAUTHORIZED: 40101,
  FORBIDDEN: 40301,
  NOT_FOUND: 40401,
  CONFLICT: 40901,
  RATE_LIMIT: 42901,
  SERVER_ERROR: 50001,
  STOCK_NOT_ENOUGH: 51001,
  COUPON_UNAVAILABLE: 51002,
  ORDER_STATUS_INVALID: 51003,
  DUPLICATE_REQUEST: 51004,
} as const

// ---------- 认证 ----------

export interface User {
  id: number
  email: string
  nickname: string
  role: string
  created_at: string
}

export interface AuthTokens {
  access_token: string
  refresh_token: string
  access_expires_in: number
  refresh_expires_in: number
}

/** /auth/login、/auth/register 的 data */
export interface AuthResult extends AuthTokens {
  user: User
}

// ---------- 商品 ----------

export interface Category {
  id: number
  name: string
  sort: number
}

export interface Product {
  id: number
  category_id: number
  category_name?: string
  name: string
  description: string
  /** 单位：分 */
  price_cents: number
  stock: number
  status: number
  image_url: string
  created_at: string
}

export interface Paged<T> {
  items: T[]
  page: number
  page_size: number
  total: number
}

export type ProductSort = 'new' | 'price_asc' | 'price_desc'

// ---------- 购物车 ----------

export interface CartItem {
  product_id: number
  name: string
  image_url: string
  price_cents: number
  quantity: number
  amount_cents: number
  stock: number
  status: number
  available: boolean
}

export interface Cart {
  items: CartItem[]
  total_quantity: number
  total_amount_cents: number
}

// ---------- 优惠券 ----------

export type CouponType = 'fixed' | 'percent'

/** POST /coupons/:code/claim 的 data */
export interface Coupon {
  id: number
  code: string
  name: string
  type: CouponType
  value: number
  min_amount_cents: number
  total: number
  used: number
  start_at: string
  end_at: string
}

export type UserCouponStatus = 'unused' | 'used'

/** GET /coupons/mine 的 data 元素 */
export interface UserCoupon {
  user_coupon_id: number
  coupon_id: number
  code: string
  name: string
  type: CouponType
  value: number
  min_amount_cents: number
  status: UserCouponStatus
  start_at: string
  end_at: string
  used_at: string | null
}

// ---------- 订单 ----------

export type OrderStatus =
  | 'pending_payment'
  | 'paid'
  | 'shipped'
  | 'completed'
  | 'cancelled'

export interface OrderItem {
  product_id: number
  product_name: string
  price_cents: number
  quantity: number
  amount_cents: number
}

export interface Order {
  order_no: string
  status: OrderStatus
  total_amount_cents: number
  discount_cents: number
  pay_amount_cents: number
  /** 后端 omitempty，可能缺省 */
  coupon_id?: number | null
  remark?: string
  expires_at: string
  /** 后端 omitempty，可能缺省 */
  paid_at?: string | null
  created_at: string
  items: OrderItem[]
}

export interface CreateOrderItem {
  product_id: number
  quantity: number
}

export interface CreateOrderPayload {
  items: CreateOrderItem[]
  coupon_code?: string
  remark?: string
}

// ---------- 支付 ----------

/** 契约 §6：`GET /payments/:paymentNo` 的 status 取值 */
export type PaymentStatus = 'pending' | 'paid' | 'failed' | 'refunded'

/** POST /orders/:orderNo/payment 的 data */
export interface PaymentCreateResult {
  payment_no: string
  order_no: string
  amount_cents: number
  status: PaymentStatus
  pay_url: string
}

/** GET /payments/:paymentNo 的 data */
export interface Payment {
  id: number
  payment_no: string
  order_no: string
  provider: string
  amount_cents: number
  status: PaymentStatus
  paid_at?: string | null
  /** 仅 status === 'refunded' 时非空（管理端取消已支付订单触发退款） */
  refunded_at?: string | null
  created_at: string
}
