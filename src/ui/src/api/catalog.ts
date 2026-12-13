import { api } from './index'

/** One tested cleaning recipe: a task and the SQL expression that does it. */
export interface CookbookItem {
  task: string
  expression: string
  note?: string
  /** A condition for a filter step; otherwise a derived column. */
  filter?: boolean
}

let cached: Promise<CookbookItem[]> | null = null

export const catalogApi = {
  /** The expression cookbook, fetched once. Every entry is run against the real engine by a backend test. */
  cookbook(): Promise<CookbookItem[]> {
    cached ??= api<{ expressions: { cookbook?: CookbookItem[] } }>('GET', '/catalog')
      .then((catalog) => catalog.expressions.cookbook ?? [])
      .catch((error: unknown) => {
        cached = null // try again next time; the picker is optional
        throw error
      })
    return cached
  },
}
