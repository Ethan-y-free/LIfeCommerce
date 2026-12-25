import { useEffect, useState, type FormEvent } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { errorMessage } from '../api/client'
import { productApi } from '../api/products'
import type { Category, Paged, Product, ProductSort } from '../api/types'
import EmptyState from '../components/EmptyState'
import ErrorAlert from '../components/ErrorAlert'
import Loading from '../components/Loading'
import Pagination from '../components/Pagination'
import ProductImage from '../components/ProductImage'
import { formatCents } from '../utils/money'

const PAGE_SIZE = 12

const SORT_OPTIONS: Array<{ value: ProductSort | ''; label: string }> = [
  { value: '', label: '默认排序' },
  { value: 'new', label: '最新' },
  { value: 'price_asc', label: '价格从低到高' },
  { value: 'price_desc', label: '价格从高到低' },
]

export default function ProductListPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const [categories, setCategories] = useState<Category[]>([])
  const [data, setData] = useState<Paged<Product> | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reloadKey, setReloadKey] = useState(0)

  const page = Math.max(1, Number(searchParams.get('page') || '1') || 1)
  const categoryId = Number(searchParams.get('category_id') || '0') || 0
  const keyword = searchParams.get('keyword') ?? ''
  const sort = (searchParams.get('sort') ?? '') as ProductSort | ''
  const [keywordInput, setKeywordInput] = useState(keyword)

  function updateParams(
    patch: Record<string, string | null>,
    resetPage = true,
  ) {
    const next = new URLSearchParams(searchParams)
    for (const [key, value] of Object.entries(patch)) {
      if (value === null || value === '') next.delete(key)
      else next.set(key, value)
    }
    if (resetPage) next.delete('page')
    setSearchParams(next)
  }

  function handleSearch(e: FormEvent) {
    e.preventDefault()
    updateParams({ keyword: keywordInput.trim() || null })
  }

  // 分类只拉一次
  useEffect(() => {
    let cancelled = false
    productApi
      .listCategories()
      .then((list) => {
        if (!cancelled) setCategories(list ?? [])
      })
      .catch(() => {
        // 分类失败不阻塞商品列表
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError(null)
    productApi
      .list({
        page,
        page_size: PAGE_SIZE,
        category_id: categoryId || undefined,
        keyword: keyword || undefined,
        sort: sort || undefined,
      })
      .then((res) => {
        if (cancelled) return
        setData(res)
        setLoading(false)
      })
      .catch((err) => {
        if (cancelled) return
        setError(errorMessage(err, '商品加载失败'))
        setLoading(false)
      })
    return () => {
      cancelled = true
    }
  }, [page, categoryId, keyword, sort, reloadKey])

  const items = data?.items ?? []

  return (
    <div>
      <h1 className="mb-4 text-xl font-bold text-slate-900">商品列表</h1>

      <div className="mb-5 flex flex-wrap items-center gap-3 rounded-lg border border-slate-200 bg-white p-3">
        <select
          value={categoryId || ''}
          onChange={(e) =>
            updateParams({ category_id: e.target.value || null })
          }
          className="rounded border border-slate-300 px-2 py-1.5 text-sm"
        >
          <option value="">全部分类</option>
          {categories.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </select>

        <select
          value={sort}
          onChange={(e) => updateParams({ sort: e.target.value || null })}
          className="rounded border border-slate-300 px-2 py-1.5 text-sm"
        >
          {SORT_OPTIONS.map((opt) => (
            <option key={opt.label} value={opt.value}>
              {opt.label}
            </option>
          ))}
        </select>

        <form onSubmit={handleSearch} className="ml-auto flex items-center gap-2">
          <input
            type="search"
            value={keywordInput}
            onChange={(e) => setKeywordInput(e.target.value)}
            placeholder="搜索商品名称"
            className="w-48 rounded border border-slate-300 px-3 py-1.5 text-sm outline-none focus:border-slate-500"
          />
          <button
            type="submit"
            className="rounded bg-slate-900 px-3 py-1.5 text-sm text-white hover:bg-slate-700"
          >
            搜索
          </button>
          {keyword && (
            <button
              type="button"
              onClick={() => {
                setKeywordInput('')
                updateParams({ keyword: null })
              }}
              className="text-sm text-slate-500 hover:text-slate-700"
            >
              清空
            </button>
          )}
        </form>
      </div>

      {error && (
        <div className="mb-4">
          <ErrorAlert message={error} onRetry={() => setReloadKey((k) => k + 1)} />
        </div>
      )}

      {loading ? (
        <Loading />
      ) : items.length === 0 ? (
        <EmptyState
          title="没有符合条件的商品"
          description="试试切换分类或清空搜索关键词"
          action={
            <button
              type="button"
              onClick={() => {
                setKeywordInput('')
                setSearchParams(new URLSearchParams())
              }}
              className="rounded border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100"
            >
              重置筛选
            </button>
          }
        />
      ) : (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 md:grid-cols-3">
          {items.map((product) => (
            <Link
              key={product.id}
              to={`/products/${product.id}`}
              className="block rounded-lg border border-slate-200 bg-white p-3 transition hover:border-slate-400"
            >
              <ProductImage src={product.image_url} alt={product.name} />
              <div className="mt-3">
                <p className="line-clamp-1 font-medium text-slate-800">
                  {product.name}
                </p>
                <p className="mt-1 line-clamp-2 text-xs text-slate-500">
                  {product.description || '暂无描述'}
                </p>
                <div className="mt-2 flex items-center justify-between">
                  <span className="text-base font-bold text-red-600">
                    {formatCents(product.price_cents)}
                  </span>
                  <span className="text-xs text-slate-400">
                    库存 {product.stock}
                  </span>
                </div>
                {product.status !== 1 && (
                  <span className="mt-1 inline-block rounded bg-slate-200 px-1.5 py-0.5 text-xs text-slate-600">
                    已下架
                  </span>
                )}
              </div>
            </Link>
          ))}
        </div>
      )}

      {data && (
        <Pagination
          page={data.page || page}
          pageSize={data.page_size || PAGE_SIZE}
          total={data.total}
          onChange={(next) => updateParams({ page: String(next) }, false)}
        />
      )}
    </div>
  )
}
