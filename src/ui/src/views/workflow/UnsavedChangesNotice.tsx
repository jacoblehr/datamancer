interface Props {
  onSave: () => void
  onDiscard: () => void
  onKeepEditing: () => void
}

/** Shown when leaving a step whose edits are not saved. */
export function UnsavedChangesNotice({ onSave, onDiscard, onKeepEditing }: Props) {
  return (
    <div className="mx-3 mt-3 rounded border border-warning/30 bg-warning/[0.08] px-3 py-2 text-xs" role="alertdialog" aria-labelledby="unsaved-title">
      <p id="unsaved-title" className="mb-1 font-semibold text-warning">Unsaved step changes</p>
      <p className="mb-2 text-gray-300">Save or discard them before leaving this step.</p>
      <div className="flex gap-2">
        <button className="btn-primary px-2 py-1 text-xs" onClick={onSave}>Save</button>
        <button className="btn-ghost px-2 py-1 text-xs" onClick={onDiscard}>Discard</button>
        <button className="btn-ghost ml-auto px-2 py-1 text-xs" onClick={onKeepEditing}>Keep editing</button>
      </div>
    </div>
  )
}
