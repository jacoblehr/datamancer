/** "just now", "5m ago", "3d ago", "2mo ago"… for a timestamp. */
export function formatRelativeTime(value: string) {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return 'recently'
  const diff = Date.now() - date.getTime()
  const seconds = Math.floor(diff / 1000)
  if (seconds < 60) return 'just now'
  const minutes = Math.floor(seconds / 60)
  if (minutes < 60) return `${minutes}m ago`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h ago`
  const days = Math.floor(hours / 24)
  if (days < 7) return `${days}d ago`
  const weeks = Math.floor(days / 7)
  if (weeks < 5) return `${weeks}w ago`
  const months = Math.floor(days / 30)
  if (months < 12) return `${months}mo ago`
  return `${Math.floor(months / 12)}y ago`
}

/**
 * A name without its data-file extension, for suggesting export filenames:
 * a workflow named after "members.csv" should not export "members.csv.csv".
 * Only known extensions are removed, so "report v1.2" is left alone.
 */
export function stripDataExtension(name: string): string {
  return name.replace(/\.(csv|tsv|xlsx|parquet|json)$/i, '')
}
