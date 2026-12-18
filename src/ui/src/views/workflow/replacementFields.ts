export interface ReplacementFields { key: string; target: string; value: string }

/** Prefill when the headers give us one clear mapping; never choose by position. */
export function suggestReplacementFields(main: string[], reference: string[]): ReplacementFields {
  const shared = main.filter((name) => reference.includes(name))
  const keyNames = shared.filter((name) => /^(id|key)$|_id$/i.test(name))
  const key = keyNames.length === 1 ? keyNames[0] : shared.length === 1 ? shared[0] : ''
  const targets = main.filter((name) => name !== key)
  const values = reference.filter((name) => name !== key)
  const sameName = targets.filter((name) => values.includes(name))
  const target = sameName.length === 1 ? sameName[0] : targets.length === 1 ? targets[0] : ''
  const value = target && values.includes(target) ? target : values.length === 1 ? values[0] : ''
  return { key, target, value }
}

export function nextReplacementInput(used: string[]): string {
  let name = 'replacements'
  for (let i = 2; used.includes(name); i++) name = `replacements-${i}`
  return name
}
