/** 错误提示：文案直接用契约返回的 message（见 api/client.ts 的 errorMessage）。 */
export default function ErrorAlert({
  message,
  onRetry,
}: {
  message: string
  onRetry?: () => void
}) {
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700"
    >
      <span className="flex-1">{message}</span>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="shrink-0 rounded border border-red-300 px-2 py-0.5 text-red-700 hover:bg-red-100"
        >
          重试
        </button>
      )}
    </div>
  )
}
