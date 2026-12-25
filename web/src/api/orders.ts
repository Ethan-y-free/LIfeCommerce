import { cleanParams, get, post } from './client'
import type { CreateOrderPayload, Order, OrderStatus, Paged } from './types'

export interface OrderListQuery {
  page?: number
  page_size?: number
  status?: OrderStatus | ''
}

export const orderApi = {
  /**
   * POST /orders 🔒
   * 必须带 Idempotency-Key（重复提交返回同一张订单）。
   */
  create: (payload: CreateOrderPayload, idempotencyKey: string) =>
    post<Order>('/orders', payload, {
      headers: { 'Idempotency-Key': idempotencyKey },
    }),

  /** GET /orders?page&page_size&status 🔒 */
  list: (query: OrderListQuery = {}) =>
    get<Paged<Order>>('/orders', { params: cleanParams({ ...query }) }),

  /** GET /orders/:orderNo 🔒 */
  detail: (orderNo: string) =>
    get<Order>(`/orders/${encodeURIComponent(orderNo)}`),

  /** POST /orders/:orderNo/cancel 🔒 → 状态变 cancelled，库存与券已回退 */
  cancel: (orderNo: string) =>
    post<Order>(`/orders/${encodeURIComponent(orderNo)}/cancel`),
}
