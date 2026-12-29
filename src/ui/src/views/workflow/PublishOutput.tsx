import { useId, type ReactNode } from 'react'
import { Upload } from 'lucide-react'
import { fileName, publishStatusText, publishTime } from './publishText'
import type { PublishController } from './usePublishOutput'

/**
 * The publish state line and its button. It announces nothing itself: the
 * workbench has one live region, however many places show this.
 */
export function PublishOutput({ publish, compact = false, action, note }: {
  publish: PublishController
  /** The bar under the data: two lines at most, clipping what Details shows whole. */
  compact?: boolean
  /** Follows the Publish button. */
  action?: ReactNode
  /** Shares the second line with the last publication or the failure. */
  note?: ReactNode
}) {
  const statusId = useId()
  const { state, unreachable, publishing, failure } = publish
  const enabled = !publishing && !unreachable && (state?.state === 'ready' || state?.state === 'published')
  const last = state?.lastPublished
  // The same states publishStatusText words as published, or as something else.
  const published = !publishing && !unreachable && state?.state === 'published' ? last : undefined
  // Compact has one second line, so a failure takes the last publication's place.
  const earlier = state?.state !== 'published' && !(compact && failure) ? last : undefined
  const failed = failure && (
    <div className={`flex min-w-0 items-center gap-2 text-danger ${compact ? '' : 'flex-wrap'}`}>
      <span className={`min-w-0 ${compact ? 'truncate' : 'break-words'}`} title={failure.message}>{failure.message}</span>
      {enabled && <button type="button" className="btn-ghost flex-none px-2 py-0.5 text-xs" onClick={() => void publish.publish()}>Try again</button>}
      <button type="button" className="btn-ghost flex-none px-2 py-0.5 text-xs" title={failure.detail}
        onClick={() => void navigator.clipboard.writeText(failure.detail)}>Copy details</button>
    </div>
  )
  return (
    <div className="flex min-w-0 flex-col gap-1 text-xs" data-testid="publish-output">
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        {/* The basis lets a long file name clip beside the buttons instead of pushing them down. */}
        <div className="min-w-0 max-w-max flex-[1_1_16rem]">
          {published
            ? <ClippedPath id={statusId} words={`Published ${publishTime(published.time)} to `} path={published.path} className="text-gray-100" />
            : <span id={statusId} className="break-words text-gray-100">{publishStatusText(publish)}</span>}
        </div>
        <div className="flex flex-none items-center gap-x-3">
          {/* Stays focusable when off, so the reason can be read. */}
          <button type="button" className="btn-ghost flex-none gap-1 border border-surface-border px-2 py-0.5 text-xs aria-disabled:cursor-not-allowed aria-disabled:opacity-60"
            aria-disabled={!enabled} aria-describedby={statusId} onClick={() => void publish.publish()}>
            <Upload size={12} aria-hidden /> Publish output
          </button>
          {action}
        </div>
      </div>
      {(earlier || note || (compact && failed)) && (
        <div className="flex min-w-0 items-center gap-x-3">
          {compact && failed}
          {/* Beside a message the file name gives way first, down to a readable stub. */}
          {earlier && <ClippedPath words={`Last published ${publishTime(earlier.time)} to `} path={earlier.path} className={`text-gray-400 ${note ? 'min-w-[18rem] shrink-[999]' : ''}`} />}
          {note}
        </div>
      )}
      {!compact && failed}
    </div>
  )
}

/** One line: the words stay whole and the file name takes what is left. */
function ClippedPath({ id, words, path, className }: { id?: string; words: string; path: string; className: string }) {
  const name = fileName(path)
  return (
    <p id={id} className={`flex min-w-0 ${className}`} title={`${words}${name} (${path})`}>
      <span className="flex-none whitespace-pre">{words}</span>
      <span className="min-w-0 truncate">{name}</span>
    </p>
  )
}
