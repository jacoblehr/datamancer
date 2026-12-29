/** A file that could not be opened; the raw reason is there to copy. */
export function ImportFailure({ message, details, oneLine = false }: { message: string; details: string; oneLine?: boolean }) {
  return (
    <div role="alert" className={`flex min-w-0 items-center gap-2 text-xs text-danger ${oneLine ? '' : 'mt-1.5 flex-wrap'}`}>
      <span className={`min-w-0 ${oneLine ? 'truncate' : '[overflow-wrap:anywhere]'}`} title={oneLine ? message : undefined}>{message}</span>
      <button type="button" className="btn-ghost flex-none px-2 py-0.5 text-xs" title={details}
        onClick={() => void navigator.clipboard.writeText(details)}>Copy details</button>
    </div>
  )
}
