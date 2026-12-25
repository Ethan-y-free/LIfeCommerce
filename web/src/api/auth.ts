import { get, post, put } from './client'
import type { AuthResult, AuthTokens, User } from './types'

export interface RegisterPayload {
  email: string
  password: string
  nickname: string
}

export interface LoginPayload {
  email: string
  password: string
}

export const authApi = {
  /** POST /auth/register → 201 */
  register: (payload: RegisterPayload) =>
    post<AuthResult>('/auth/register', payload),

  /** POST /auth/login → 200 */
  login: (payload: LoginPayload) => post<AuthResult>('/auth/login', payload),

  /** POST /auth/refresh（刷新即旋转，返回新的 refresh_token） */
  refresh: (refreshToken: string) =>
    post<AuthTokens>('/auth/refresh', { refresh_token: refreshToken }),

  /** POST /auth/logout 🔒 → data: { logged_out: true } */
  logout: (refreshToken: string) =>
    post<{ logged_out: boolean }>('/auth/logout', {
      refresh_token: refreshToken,
    }),

  /** GET /users/me 🔒 */
  me: () => get<User>('/users/me'),

  /** PUT /users/me/password 🔒 → 204（所有旧令牌失效，需重新登录） */
  changePassword: (payload: { old_password: string; new_password: string }) =>
    put<void>('/users/me/password', payload),
}
