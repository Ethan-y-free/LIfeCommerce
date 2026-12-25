import { useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { authApi } from '../api/auth'
import { setUnauthorizedHandler } from '../api/client'
import { useAuthStore } from '../stores/auth'
import { useCartStore } from '../stores/cart'

/**
 * 把 react-router 的 navigate 注入 axios 拦截器（401 统一跳登录，不整页刷新），
 * 并在只有 token、没有用户信息时补拉一次 /users/me。
 */
export default function AuthBridge() {
  const navigate = useNavigate()
  const accessToken = useAuthStore((s) => s.accessToken)
  const user = useAuthStore((s) => s.user)

  useEffect(() => {
    setUnauthorizedHandler(() => {
      useCartStore.getState().reset()
      if (window.location.pathname !== '/login') {
        navigate('/login', {
          replace: true,
          state: { from: `${window.location.pathname}${window.location.search}` },
        })
      }
    })
    return () => setUnauthorizedHandler(null)
  }, [navigate])

  useEffect(() => {
    if (!accessToken || user) return
    let cancelled = false
    authApi
      .me()
      .then((me) => {
        if (!cancelled) useAuthStore.getState().setUser(me)
      })
      .catch(() => {
        // 401 已由拦截器处理；其它错误忽略，导航栏仍可显示邮箱
      })
    return () => {
      cancelled = true
    }
  }, [accessToken, user])

  return null
}
