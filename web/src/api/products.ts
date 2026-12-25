import { cleanParams, get } from './client'
import type { Category, Paged, Product, ProductSort } from './types'

export interface ProductListQuery {
  page?: number
  page_size?: number
  category_id?: number
  keyword?: string
  sort?: ProductSort
}

export const productApi = {
  /** GET /categories */
  listCategories: () => get<Category[]>('/categories'),

  /** GET /products?page&page_size&category_id&keyword&sort=new|price_asc|price_desc */
  list: (query: ProductListQuery = {}) =>
    get<Paged<Product>>('/products', { params: cleanParams({ ...query }) }),

  /** GET /products/:id */
  detail: (id: number | string) => get<Product>(`/products/${id}`),
}
