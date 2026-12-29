import { useId } from 'react'
import { Upload } from 'lucide-react'
import { fileName, publishStatusText, publishTime } from './publishText'
import type { PublishController } from './usePublishOutput'

/**
 * The publish state line and its button. It announces nothing itself: the
 * workbench has one live region, however many places show this.
 */
export function PublishOutput({ publish, compact = false }: { publish: PublishController; compact?: boolean }) {
  const statusId = useId()
  const { state, unreachable, publishing, failure } = publish
  const enabled = !publishing && !unreachable && (state?.state === 'ready' || state?.state === 'published')
  const last = state?.lastPublished
  // Compact is the bar under the data: at most two lines, so the second holds
  // the failure or else the last publish, clipped. Details shows both whole.
  const lastLine = last && state.state !== 'published' && !(compact && failure)
    ? `Last published ${publishTime(last.time)} to ${fileName(last.path)}` : null
  const clip = compact ? 'truncate' : 'break-words'
  return (
    <div className="flex min-w-0 flex-col gap-1 text-xs" data-testid="publish-output">
      <div className={`flex min-w-0 items-center gap-x-3 gap-y-1 ${compact ? '' : 'flex-wrap'}`}>
        <span id={statusId} className="min-w-0 break-words text-gray-100" title={state?.state === 'published' ? last?.path : undefined}>
          {publishStatusText(publish)}
        </span>
        {/* Stays focusable when off, so the reason can be read. */}
        <button type="button" className="btn-ghost flex-none gap-1 border border-surface-border px-2 py-0.5 text-xs aria-disabled:cursor-not-allowed aria-disabled:opacity-60"
          aria-disabled={!enabled} aria-describedby={statusId} onClick={() => void publish.publish()}>
          <Upload size={12} aria-hidden /> Publish output
        </button>
      </div>
      {lastLine && <p className={`min-w-0 text-gray-400 ${clip}`} title={`${lastLine} (${last!.path})`}>{lastLine}</p>}
      {failure && (
        <div className={`flex min-w-0 items-center gap-2 text-danger ${compact ? '' : 'flex-wrap'}`}>
          <span className={`min-w-0 ${clip}`} title={failure.message}>{failure.message}</span>
          {enabled && <button type="button" className="btn-ghost flex-none px-2 py-0.5 text-xs" onClick={() => void publish.publish()}>Try again</button>}
          <button type="button" className="btn-ghost flex-none px-2 py-0.5 text-xs" title={failure.detail}
            onClick={() => void navigator.clipboard.writeText(failure.detail)}>Copy details</button>
        </div>
      )}
    </div>
  )
}
