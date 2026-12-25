import { get, post } from './client'
import type { Coupon, UserCoupon } from './types'

export const couponApi = {
  /** POST /coupons/:code/claim 🔒 */
  claim: (code: string) =>
    post<Coupon>(`/coupons/${encodeURIComponent(code)}/claim`),

  /** GET /coupons/mine 🔒 */
  mine: () => get<UserCoupon[]>('/coupons/mine'),
}
