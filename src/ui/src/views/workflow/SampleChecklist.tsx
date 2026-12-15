import { useState } from 'react'
import clsx from 'clsx'
import { CheckCircle2, ChevronDown, ChevronRight, Circle, GraduationCap, X } from 'lucide-react'
import { CHECKLIST, type ChecklistStep } from './useSampleChecklist'

interface Props {
  done: ChecklistStep[]
  onDismiss: () => void
}

/**
 * Guided walkthrough for the sample project; steps tick off from real actions.
 * Once started it folds to one line (progress and the next step) so the
 * workflow's steps keep the room; it can be unfolded for the full list.
 */
export function SampleChecklist({ done, onDismiss }: Props) {
  const next = CHECKLIST.find((item) => !done.includes(item.id))
  const started = done.length > 0
  const [expanded, setExpanded] = useState(false)
  const showList = !started || expanded
  return (
    <section className="mx-3 mt-3 rounded-lg border border-brand/30 bg-brand/[0.06] p-2.5 text-xs" aria-labelledby="sample-guide">
      <div className="flex items-center gap-1.5">
        <GraduationCap size={14} className="flex-none text-brand" aria-hidden />
        {started ? (
          <button type="button" className="flex min-w-0 flex-1 items-center gap-1 text-left" onClick={() => setExpanded((e) => !e)}
            aria-expanded={expanded} title={expanded ? 'Fold the walkthrough' : 'Show every walkthrough step'}>
            <h2 id="sample-guide" className="flex-none font-semibold text-gray-100">Walkthrough</h2>
            {expanded ? <ChevronDown size={12} className="flex-none text-gray-400" aria-hidden /> : <ChevronRight size={12} className="flex-none text-gray-400" aria-hidden />}
          </button>
        ) : (
          <h2 id="sample-guide" className="flex-1 font-semibold text-gray-100">Sample walkthrough</h2>
        )}
        <span className="tabular-nums text-gray-400">{done.length}/{CHECKLIST.length}</span>
        <button type="button" className="icon-btn h-5 w-5" onClick={onDismiss} aria-label="Hide the walkthrough" title="Hide the walkthrough">
          <X size={12} aria-hidden />
        </button>
      </div>
      {started && (
        <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-surface-overlay" aria-hidden>
          <div className="h-full rounded-full bg-brand transition-all" style={{ width: `${(done.length / CHECKLIST.length) * 100}%` }} />
        </div>
      )}
      {showList ? (
        <ChecklistItems done={done} nextId={next?.id} />
      ) : next && (
        <p className="mt-1.5">
          <span className="text-gray-400">Next: </span>
          <span className="font-medium text-gray-100">{next.title}</span>
          <span className="block text-gray-400">{next.hint}</span>
        </p>
      )}
      {!next && <p className="mt-2 text-success">All done. You've seen the whole recurring loop.</p>}
    </section>
  )
}

function ChecklistItems({ done, nextId }: { done: ChecklistStep[]; nextId?: ChecklistStep }) {
  return (
    <ol className="mt-2 space-y-1">
      {CHECKLIST.map((item) => {
        const complete = done.includes(item.id)
        const current = item.id === nextId
        return (
          <li key={item.id} className="flex gap-1.5">
            {complete
              ? <CheckCircle2 size={13} className="mt-0.5 flex-none text-success" aria-label="Done" />
              : <Circle size={13} className={`mt-0.5 flex-none ${current ? 'text-brand' : 'text-gray-500'}`} aria-hidden />}
            <span>
              <span className={clsx(complete && 'text-gray-400 line-through', !complete && current && 'font-medium text-gray-100', !complete && !current && 'text-gray-300')}>{item.title}</span>
              {current && <span className="block text-gray-400">{item.hint}</span>}
            </span>
          </li>
        )
      })}
    </ol>
  )
}
