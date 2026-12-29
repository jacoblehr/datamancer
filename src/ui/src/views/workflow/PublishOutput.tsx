import { useId, type ReactNode } from 'react'
import { Upload } from 'lucide-react'
import { fileName, publishStatusText, publishTime } from './publishText'
import type { PublishController } from './usePublishOutput'

/**
 * The publish state line and its button. It announces nothing itself: the
 * workbench has one live region, however many places show this.
 */
export function PublishOutput({ publish, action, note }: {
  publish: PublishController
  /** Follows the Publish button. */
  action?: ReactNode
  /** Shares the second line with the last publication. */
  note?: ReactNode
}) {
  const statusId = useId()
  const { state, unreachable, publishing, failure } = publish
  const enabled = !publishing && !unreachable && (state?.state === 'ready' || state?.state === 'published')
  const last = state?.lastPublished
  return (
    <div className="flex min-w-0 flex-col gap-1 text-xs" data-testid="publish-output">
      <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
        <span id={statusId} className="min-w-0 break-words text-gray-100" title={state?.state === 'published' ? last?.path : undefined}>
          {publishStatusText(publish)}
        </span>
        {/* Stays focusable when off, so the reason can be read. */}
        <button type="button" className="btn-ghost flex-none gap-1 border border-surface-border px-2 py-0.5 text-xs aria-disabled:cursor-not-allowed aria-disabled:opacity-60"
          aria-disabled={!enabled} aria-describedby={statusId} onClick={() => void publish.publish()}>
          <Upload size={12} aria-hidden /> Publish output
        </button>
        {action}
      </div>
      {((last && state.state !== 'published') || note) && (
        <div className="flex min-w-0 items-center gap-x-3">
          {last && state.state !== 'published' && (
            <p className="min-w-0 max-w-full flex-none break-words text-gray-400" title={last.path}>Last published {publishTime(last.time)} to {fileName(last.path)}</p>
          )}
          {note}
        </div>
      )}
      {failure && (
        <div className="flex min-w-0 flex-wrap items-center gap-2 text-danger">
          <span className="min-w-0 break-words">{failure.message}</span>
          {enabled && <button type="button" className="btn-ghost px-2 py-0.5 text-xs" onClick={() => void publish.publish()}>Try again</button>}
          <button type="button" className="btn-ghost px-2 py-0.5 text-xs" title={failure.detail}
            onClick={() => void navigator.clipboard.writeText(failure.detail)}>Copy details</button>
        </div>
      )}
    </div>
  )
}
