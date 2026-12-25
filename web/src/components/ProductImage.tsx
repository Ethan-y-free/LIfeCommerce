/** 商品图：image_url 为空时用占位块，避免破图。 */
export default function ProductImage({
  src,
  alt,
  className = 'h-40 w-full',
}: {
  src?: string
  alt: string
  className?: string
}) {
  if (src) {
    return (
      <img
        src={src}
        alt={alt}
        className={`${className} rounded bg-slate-100 object-cover`}
        loading="lazy"
      />
    )
  }
  return (
    <div
      className={`${className} flex items-center justify-center rounded bg-slate-100 text-xs text-slate-400`}
    >
      无图片
    </div>
  )
}
