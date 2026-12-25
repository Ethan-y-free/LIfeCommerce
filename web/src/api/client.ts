import axios, {
  type AxiosError,
  type AxiosRequestConfig,
  type InternalAxiosRequestConfig,
} from 'axios'
import { useAuthStore } from '../stores/auth'
import type { ApiEnvelope, AuthTokens } from './types'

/**
 * 契约 Base URL：http://localhost:8080/api/v1
 * 开发期走 Vite 代理（/api → http://localhost:8080），所以这里用相对路径。
 */
export const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '/api/v1'

/** 统一的业务/HTTP 错误，message 直接取契约返回的 message。 */
export class ApiError extends Error {
  readonly code: number
  readonly status?: number

  constructor(code: number, message: string, status?: number) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

export function isApiError(err: unknown): err is ApiError {
  return err instanceof ApiError
}

/** 把任意异常转成可展示的文案，优先用后端 message。 */
export function errorMessage(err: unknown, fallback = '操作失败，请稍后重试'): string {
  if (isApiError(err)) return err.message || fallback
  if (err instanceof Error && err.message) return err.message
  return fallback
}

// ---------- 401 统一跳登录 ----------

type UnauthorizedHandler = () => void

let unauthorizedHandler: UnauthorizedHandler | null = null

/** 由 App 在 Router 内注入（用 react-router 的 navigate，避免整页刷新）。 */
export function setUnauthorizedHandler(handler: UnauthorizedHandler | null): void {
  unauthorizedHandler = handler
}

function redirectToLogin(): void {
  if (unauthorizedHandler) {
    unauthorizedHandler()
    return
  }
  if (window.location.pathname !== '/login') {
    window.location.assign('/login')
  }
}

// ---------- 令牌刷新（单飞 + 旋转） ----------

const AUTH_PATHS = ['/auth/login', '/auth/register', '/auth/refresh']

function isAuthPath(url?: string): boolean {
  return !!url && AUTH_PATHS.some((p) => url.includes(p))
}

let refreshInFlight: Promise<string | null> | null = null

/**
 * 用 refresh_token 换新的 access/refresh。
 * 契约：刷新即旋转，旧 refresh 立即失效 → 必须保存返回的新 refresh_token。
 * 并发 401 只发一次刷新请求，其余请求等待同一个 Promise。
 */
async function refreshTokens(): Promise<string | null> {
  if (refreshInFlight) return refreshInFlight

  const { refreshToken } = useAuthStore.getState()
  if (!refreshToken) return null

  refreshInFlight = (async () => {
    try {
      // 用裸 axios，避免再次进入本实例的拦截器造成递归
      const res = await axios.post<ApiEnvelope<AuthTokens>>(
        `${API_BASE_URL}/auth/refresh`,
        { refresh_token: refreshToken },
        { timeout: 15000 },
      )
      const body = res.data
      const data = body?.data
      if (!body || body.code !== 0 || !data?.access_token || !data?.refresh_token) {
        throw new ApiError(body?.code ?? -1, body?.message || '刷新令牌失败')
      }
      useAuthStore.getState().setTokens(data.access_token, data.refresh_token)
      return data.access_token
    } catch {
      useAuthStore.getState().clear()
      return null
    } finally {
      refreshInFlight = null
    }
  })()

  return refreshInFlight
}

// ---------- axios 实例 ----------

const client = axios.create({
  baseURL: API_BASE_URL,
  timeout: 15000,
})

// 请求拦截器：自动带 Authorization: Bearer <access_token>
client.interceptors.request.use((config) => {
  const { accessToken } = useAuthStore.getState()
  if (accessToken) {
    config.headers.set('Authorization', `Bearer ${accessToken}`)
  }
  return config
})

type RetriableConfig = InternalAxiosRequestConfig & { _retried?: boolean }

// 响应拦截器：成功时直接拆包返回 data；失败时归一化为 ApiError。
client.interceptors.response.use(
  (response) => {
    if (response.status === 204) return undefined
    const body = response.data
    if (body && typeof body === 'object' && 'code' in body) {
      const envelope = body as ApiEnvelope<unknown>
      if (envelope.code !== 0) {
        throw new ApiError(envelope.code, envelope.message || '请求失败', response.status)
      }
      return envelope.data
    }
    return body
  },
  async (error: unknown) => {
    if (!axios.isAxiosError(error)) {
      return Promise.reject(error)
    }
    const axiosErr = error as AxiosError<ApiEnvelope<unknown>>
    const status = axiosErr.response?.status
    const body = axiosErr.response?.data
    const original = axiosErr.config as RetriableConfig | undefined

    if (status === 401) {
      const isAuthCall = isAuthPath(original?.url)
      if (!isAuthCall && original && !original._retried) {
        // access 过期（15 分钟）→ 尝试用 refresh 续期后重放原请求
        original._retried = true
        const newToken = await refreshTokens()
        if (newToken) {
          original.headers.set('Authorization', `Bearer ${newToken}`)
          return client.request(original)
        }
      }
      if (!isAuthCall) {
        useAuthStore.getState().clear()
        redirectToLogin()
      }
      return Promise.reject(
        new ApiError(
          body?.code ?? 40101,
          body?.message || (isAuthCall ? '邮箱或密码错误' : '登录已失效，请重新登录'),
          status,
        ),
      )
    }

    if (!axiosErr.response) {
      return Promise.reject(
        new ApiError(
          -1,
          '网络异常：无法连接后端服务（请确认 http://localhost:8080 已启动）',
        ),
      )
    }

    return Promise.reject(
      new ApiError(
        body?.code ?? status ?? -1,
        body?.message || axiosErr.message || '请求失败',
        status,
      ),
    )
  },
)

// ---------- 类型友好的调用封装（拦截器已拆包，返回值即 data） ----------

export function get<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
  return client.get(url, config) as unknown as Promise<T>
}

export function post<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  return client.post(url, data, config) as unknown as Promise<T>
}

export function put<T>(
  url: string,
  data?: unknown,
  config?: AxiosRequestConfig,
): Promise<T> {
  return client.put(url, data, config) as unknown as Promise<T>
}

export function del<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
  return client.delete(url, config) as unknown as Promise<T>
}

/** 去掉空值参数，避免把 '' 传给后端表单绑定。 */
export function cleanParams(
  params: Record<string, string | number | undefined | null>,
): Record<string, string | number> {
  const result: Record<string, string | number> = {}
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue
    result[key] = value
  }
  return result
}
