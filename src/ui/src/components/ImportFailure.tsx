/** A file that could not be opened; the raw reason is there to copy. */
export function ImportFailure({ message, details }: { message: string; details: string }) {
  return (
    <div role="alert" className="mt-1.5 flex min-w-0 flex-wrap items-center gap-2 text-xs text-danger">
      <span className="min-w-0 [overflow-wrap:anywhere]">{message}</span>
      <button type="button" className="btn-ghost px-2 py-0.5 text-xs" title={details}
        onClick={() => void navigator.clipboard.writeText(details)}>Copy details</button>
    </div>
  )
}
