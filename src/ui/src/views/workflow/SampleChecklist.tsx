import clsx from 'clsx'
import { CheckCircle2, Circle, GraduationCap, X } from 'lucide-react'
import { CHECKLIST, type ChecklistStep } from './useSampleChecklist'

interface Props {
  done: ChecklistStep[]
  onDismiss: () => void
}

/** Guided walkthrough for the sample project; steps tick off from real actions. */
export function SampleChecklist({ done, onDismiss }: Props) {
  const next = CHECKLIST.find((item) => !done.includes(item.id))
  return (
    <section className="mx-3 mt-3 rounded-lg border border-brand/30 bg-brand/[0.06] p-2.5 text-xs" aria-labelledby="sample-guide">
      <div className="flex items-center gap-1.5">
        <GraduationCap size={14} className="text-brand" aria-hidden />
        <h2 id="sample-guide" className="font-semibold text-gray-100">Sample walkthrough</h2>
        <span className="ml-auto tabular-nums text-gray-400">{done.length}/{CHECKLIST.length}</span>
        <button type="button" className="icon-btn h-5 w-5" onClick={onDismiss} aria-label="Hide the walkthrough" title="Hide the walkthrough">
          <X size={12} aria-hidden />
        </button>
      </div>
      <ol className="mt-2 space-y-1">
        {CHECKLIST.map((item) => {
          const complete = done.includes(item.id)
          const current = item.id === next?.id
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
      {!next && <p className="mt-2 text-success">All done. You've seen the whole recurring loop.</p>}
    </section>
  )
}
