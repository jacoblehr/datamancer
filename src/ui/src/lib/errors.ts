/** The backend's own text for anything thrown by an API call or a handler. */
export function errorDetails(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  if (err && typeof err === 'object' && 'message' in err && typeof err.message === 'string') return err.message
  return String(err)
}

/** A readable message for anything thrown by an API call or a handler. */
export function errorMessage(err: unknown): string {
  return plainError(errorDetails(err))
}

/** The first sentence about used columns a file lacks. */
export function missingColumnsSentence(names: string[]): string {
  return names.length === 1 ? `“${names[0]}” is not in this file.` : `${names.length} columns are not in this file.`
}

// Known backend messages, as plain sentences. The backend reports failures as
// text rather than codes, so these match its wording.
const PLAIN: [RegExp, (match: RegExpMatchArray) => string][] = [
  [/^step "([^"]*)": (?:[a-z_]+: )*op is required$/, (m) => `Step "${m[1]}" has no operation yet. Choose one, or remove the step.`],
  [/^(?:[a-z_]+: )*op is required$/, () => 'Choose an operation for this step.'],
  [/^compare findings matched fail_on$/, () => 'The comparison found differences that held back the output.'],
  [/^operation exceeded its time budget$/, () => 'This took too long and was stopped. Try a smaller input or fewer steps.'],
  [/^operation cancelled$/, () => 'The operation was cancelled.'],
  [/^internal error$/i, () => 'Something went wrong in the engine. Copy the details if you report it.'],
]

// Go package prefixes such as "transform: " or "duckdb: " name where an error
// came from, which means nothing to people reading it.
const PACKAGE_PREFIX = /^(?:(?:transform|duckdb|snapshot|workflow|catalog|recipe|domain|binding|importer|exporter|store): )+/

/** Rewrites a backend message for people; unknown messages lose only internal prefixes. */
export function plainError(raw: string): string {
  const text = raw.trim()
  if (text.includes('schema binding blocked:')) {
    const missing = [...text.matchAll(/required column "((?:[^"\\]|\\.)*)" is not mapped/g)].map((m) => m[1]!)
    if (missing.length) return `${missingColumnsSentence(missing)} ${missing.length === 1 ? 'Choose the matching column' : 'Choose matches'}, or choose another input.`
  }
  for (const [pattern, say] of PLAIN) {
    const match = text.match(pattern)
    if (match) return say(match)
  }
  const step = text.match(/^step "([^"]*)": (.*)$/s)
  if (step) return `Step "${step[1]}": ${sentence(step[2].replace(PACKAGE_PREFIX, ''))}`
  return sentence(text.replace(PACKAGE_PREFIX, ''))
}

function sentence(text: string): string {
  return text ? text[0].toUpperCase() + text.slice(1) : text
}

/** A file failed to open and the project made for it could not be discarded. */
export class ProjectKeptError extends Error {
  constructor(readonly projectName: string, cause: unknown) {
    super(errorDetails(cause))
    this.name = 'ProjectKeptError'
  }
}
