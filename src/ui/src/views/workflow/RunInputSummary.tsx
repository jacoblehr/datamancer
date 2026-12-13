export function RunInputSummary({ inputs, disabled, onChoose }: {
  inputs: ReadonlyArray<{ referenceId?: string; name: string }>
  disabled: boolean
  onChoose: (referenceId?: string) => void
}) {
  return (
    <section aria-label="Next run inputs" className="flex max-h-24 flex-wrap items-center gap-x-2 gap-y-1 overflow-y-auto border-t border-surface-border px-3 py-1 text-xs">
      <span className="font-semibold text-gray-400">Next run uses</span>
      {inputs.map(({ referenceId, name }) => {
        const label = referenceId === undefined ? 'Primary' : `Reference ${referenceId}`
        return (
          <button type="button" key={referenceId === undefined ? 'primary' : `reference:${referenceId}`}
            className="btn-ghost min-w-0 max-w-full gap-1 px-2 py-0.5 text-xs"
            title={`${label}: ${name} (choose input)`} disabled={disabled}
            onClick={() => onChoose(referenceId)}>
            <span className="truncate"><span className="text-gray-400">{label}:</span> {name}</span>
          </button>
        )
      })}
    </section>
  )
}
