interface Props {
  sampled?: boolean
  sampleRows?: number
  totalRows?: number
}

export function ProfileScopeNotice({ sampled, sampleRows, totalRows }: Props) {
  if (!sampled) return null
  return (
    <div role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-xs text-warning">
      <strong>Sample-based profile:</strong> first {(sampleRows ?? 0).toLocaleString()} of {(totalRows ?? 0).toLocaleString()} rows.
      {' '}All statistics, issues, duplicates and candidate keys below describe this sample only—not the full file.
      {' '}The first rows may not be representative.
    </div>
  )
}
