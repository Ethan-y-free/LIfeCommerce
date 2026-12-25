import { create } from 'zustand'
import { createJSONStorage, persist } from 'zustand/middleware'
import type { User } from '../api/types'

interface AuthState {
  accessToken: string | null
  refreshToken: string | null
  user: User | null
  /** 登录/注册成功后一次性写入会话 */
  setSession: (session: {
    user?: User | null
    access_token: string
    refresh_token: string
  }) => void
  /** 刷新令牌旋转后写入新的 access + refresh（必须保存新的 refresh_token） */
  setTokens: (accessToken: string, refreshToken: string) => void
  setUser: (user: User | null) => void
  clear: () => void
}

/**
 * 令牌与用户信息（持久化到 localStorage）。
 * 注意：本 store 不 import api/*，避免与 api/client.ts 形成循环依赖；
 * 登录/注册等网络调用由页面或 api/client.ts 的拦截器驱动。
 */
export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      accessToken: null,
      refreshToken: null,
      user: null,
      setSession: ({ user, access_token, refresh_token }) =>
        set({
          accessToken: access_token,
          refreshToken: refresh_token,
          user: user ?? null,
        }),
      setTokens: (accessToken, refreshToken) =>
        set({ accessToken, refreshToken }),
      setUser: (user) => set({ user }),
      clear: () => set({ accessToken: null, refreshToken: null, user: null }),
    }),
    {
      name: 'lifeshop-auth',
      storage: createJSONStorage(() => localStorage),
    },
  ),
)
