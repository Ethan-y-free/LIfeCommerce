import { Link } from 'react-router-dom'

export default function NotFoundPage() {
  return (
    <div className="py-16 text-center">
      <p className="text-3xl font-bold text-slate-300">404</p>
      <p className="mt-2 text-slate-600">页面不存在</p>
      <Link
        to="/products"
        className="mt-4 inline-block rounded bg-slate-900 px-4 py-2 text-sm text-white hover:bg-slate-700"
      >
        回商品列表
      </Link>
    </div>
  )
}
