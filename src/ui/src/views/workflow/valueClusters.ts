export interface ValueCount {
  value: string
  count: number
}

/** Case, surrounding space and separators don't make a value different. */
function clusterKey(value: string): string {
  return value.trim().toLowerCase().replace(/[\s._-]+/g, ' ')
}

/** Prefer a tidy spelling: trimmed, capitalised like a name, spelled out rather than abbreviated, then the most frequent. */
function score(v: ValueCount): number {
  const trimmed = v.value === v.value.trim()
  const text = v.value.trim()
  const titled = /^[A-Z][a-z]/.test(text) || (text.length > 0 && text === text.toUpperCase() && /^[A-Z0-9 ]+$/.test(text) && text.length <= 3)
  return (trimmed ? 1_000_000 : 0) + (titled ? 100_000 : 0) + Math.min(text.length, 50) * 1_000 + v.count
}

/**
 * Suggests a map_enum mapping that merges spellings of the same value:
 * case and spacing variants ("north", "NORTH ", "North"), and one- or
 * two-letter codes that abbreviate exactly one longer value ("N" → "North").
 * Each group maps to its tidiest, most common spelling. Values that are
 * already canonical are left out.
 */
export function suggestMapping(values: ValueCount[]): Record<string, string> {
  const groups = new Map<string, ValueCount[]>()
  for (const v of values) {
    if (v.value.trim() === '') continue
    const key = clusterKey(v.value)
    groups.set(key, [...(groups.get(key) ?? []), v])
  }
  // Fold short codes into the single longer value they abbreviate.
  const keys = [...groups.keys()]
  for (const short of keys) {
    if (short.length > 2) continue
    const targets = keys.filter((k) => k.length > 2 && k.startsWith(short) && groups.has(k))
    if (targets.length !== 1) continue
    groups.set(targets[0], [...groups.get(targets[0])!, ...groups.get(short)!])
    groups.delete(short)
  }
  const mapping: Record<string, string> = {}
  for (const members of groups.values()) {
    if (members.length < 2 && members[0].value === members[0].value.trim()) continue
    const canonical = [...members].sort((a, b) => score(b) - score(a))[0].value.trim()
    for (const m of members) {
      if (m.value !== canonical) mapping[m.value] = canonical
    }
  }
  return mapping
}
