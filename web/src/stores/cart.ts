import { create } from 'zustand'
import type { Cart } from '../api/types'

export const EMPTY_CART: Cart = {
  items: [],
  total_quantity: 0,
  total_amount_cents: 0,
}

interface CartState {
  cart: Cart
  /** 是否已经向后端拉取过购物车（未登录或未拉取时为 false） */
  loaded: boolean
  setCart: (cart: Cart) => void
  reset: () => void
}

/** 购物车只在内存中保存一份，导航栏角标与各页面共用。 */
export const useCartStore = create<CartState>((set) => ({
  cart: EMPTY_CART,
  loaded: false,
  setCart: (cart) => set({ cart, loaded: true }),
  reset: () => set({ cart: EMPTY_CART, loaded: false }),
}))
