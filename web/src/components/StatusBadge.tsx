import type { OrderStatus } from '../api/types'
import { orderStatusText } from '../utils/format'

const STATUS_CLASS: Record<OrderStatus, string> = {
  pending_payment: 'bg-amber-100 text-amber-800',
  paid: 'bg-emerald-100 text-emerald-800',
  shipped: 'bg-sky-100 text-sky-800',
  completed: 'bg-slate-200 text-slate-700',
  cancelled: 'bg-red-100 text-red-700',
}

export default function StatusBadge({ status }: { status: OrderStatus | string }) {
  const cls = STATUS_CLASS[status as OrderStatus] ?? 'bg-slate-100 text-slate-600'
  return (
    <span className={`inline-block rounded px-2 py-0.5 text-xs font-medium ${cls}`}>
      {orderStatusText(status)}
    </span>
  )
}
