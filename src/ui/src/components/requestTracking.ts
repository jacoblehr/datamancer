export interface RequestTracker {
  begin: () => number
  isCurrent: (token: number) => boolean
  invalidate: () => void
}

export function createRequestTracker(): RequestTracker {
  let currentToken = 0

  return {
    begin() {
      currentToken += 1
      return currentToken
    },
    isCurrent(token: number) {
      return token === currentToken
    },
    invalidate() {
      currentToken += 1
    },
  }
}

export function getAutoSelectedTable(
  queryMode: 'table' | 'query',
  currentTable: string,
  tables: string[],
): string {
  if (queryMode !== 'table' || currentTable || tables.length === 0) {
    return currentTable
  }

  return tables[0]
}