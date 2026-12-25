import { del, get, post, put } from './client'
import type { Cart } from './types'

export const cartApi = {
  /** GET /cart 🔒 */
  get: () => get<Cart>('/cart'),

  /** POST /cart/items 🔒 { product_id, quantity } → Cart */
  addItem: (productId: number, quantity: number) =>
    post<Cart>('/cart/items', { product_id: productId, quantity }),

  /** PUT /cart/items/:productID 🔒 { quantity }（0 等于删除）→ Cart */
  updateItem: (productId: number, quantity: number) =>
    put<Cart>(`/cart/items/${productId}`, { quantity }),

  /** DELETE /cart/items/:productID 🔒 → Cart */
  removeItem: (productId: number) => del<Cart>(`/cart/items/${productId}`),

  /** DELETE /cart 🔒 → { cleared: true } */
  clear: () => del<{ cleared: boolean }>('/cart'),
}
