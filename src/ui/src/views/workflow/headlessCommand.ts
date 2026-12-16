export interface HeadlessCommandOptions {
  recipePath: string
  primaryPath: string
  references: ReadonlyArray<readonly [string, string]>
  outPath: string
  failOnDrift: boolean
  /** Also write an HTML run report here. */
  reportPath?: string
}

/** Quotes a shell argument only when it needs it. */
export function shellQuote(value: string): string {
  if (value !== '' && /^[\w@%+=:,./-]+$/.test(value)) return value
  return `'${value.replace(/'/g, `'\\''`)}'`
}

/** The datamancer-backend command that runs a recipe without the desktop app. */
export function headlessCommand({ recipePath, primaryPath, references, outPath, failOnDrift, reportPath }: HeadlessCommandOptions): string {
  const lines = [
    `datamancer-backend run --recipe ${shellQuote(recipePath)}`,
    `--input ${shellQuote(primaryPath)}`,
    ...references.map(([name, path]) => `--input ${shellQuote(`${name}=${path}`)}`),
    `--out ${shellQuote(outPath)}${failOnDrift ? ' --fail-on-drift' : ''}`,
    ...(reportPath ? [`--report ${shellQuote(reportPath)}`] : []),
  ]
  return lines.join(' \\\n  ')
}

export const EXIT_CODES: ReadonlyArray<readonly [number, string]> = [
  [0, 'Success: output written'],
  [1, 'Failure (bad recipe, unreadable file, step error)'],
  [2, 'An input needs a column-mapping decision: add aliases to the contract for unattended runs'],
  [3, 'Input drift with --fail-on-drift, or a check step failed: output left untouched'],
]
