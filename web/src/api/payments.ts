import { get, post } from './client'
import type { Payment, PaymentCreateResult } from './types'

export const paymentApi = {
  /** POST /orders/:orderNo/payment 🔒（幂等：同一订单返回同一支付单） */
  create: (orderNo: string) =>
    post<PaymentCreateResult>(
      `/orders/${encodeURIComponent(orderNo)}/payment`,
    ),

  /** GET /payments/:paymentNo 🔒 */
  detail: (paymentNo: string) =>
    get<Payment>(`/payments/${encodeURIComponent(paymentNo)}`),
}
