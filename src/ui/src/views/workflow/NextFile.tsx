import { Upload } from 'lucide-react'
import { ImportFailure } from '../../components/ImportFailure'

/**
 * "Run on a new file…" in words, under the run bar, so the next file can be
 * chosen with the step rail hidden. Choosing a file never runs it.
 */
export function NextFileButton({ busy, describedBy, onChoose }: {
  busy: boolean
  describedBy?: string
  onChoose: () => void
}) {
  return (
    // Stays focusable when off, so the reason can be read.
    <button type="button" className="btn-ghost flex-none gap-1 border border-surface-border px-2 py-0.5 text-xs aria-disabled:cursor-not-allowed aria-disabled:opacity-60"
      data-testid="next-file" aria-disabled={busy} aria-describedby={describedBy} onClick={() => { if (!busy) onChoose() }}>
      <Upload size={12} aria-hidden /> Run on a new file…
    </button>
  )
}

/** What happened to the last file chosen, clipped to one line. Renders nothing otherwise. */
export function nextFileNote(selectedName: string | null, failure: { message: string; details: string } | null) {
  if (failure) return <ImportFailure {...failure} oneLine />
  if (!selectedName) return null
  const words = ' is selected. Not run yet.'
  return (
    <p className="flex min-w-0 text-gray-200" title={`${selectedName}${words}`}>
      <span className="min-w-0 truncate">{selectedName}</span>
      <span className="flex-none whitespace-pre">{words}</span>
    </p>
  )
}
