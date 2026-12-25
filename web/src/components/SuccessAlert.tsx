export default function SuccessAlert({ message }: { message: string }) {
  return (
    <div className="rounded border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700">
      {message}
    </div>
  )
}
