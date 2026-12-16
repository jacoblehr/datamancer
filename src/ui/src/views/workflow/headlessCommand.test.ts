import { describe, expect, it } from 'vitest'
import { headlessCommand, shellQuote } from './headlessCommand'

describe('headlessCommand', () => {
  it('builds the sample walkthrough command', () => {
    expect(headlessCommand({
      recipePath: 'monthly-orders.recipe.yaml',
      primaryPath: '/data/orders 2025-02.csv',
      references: [['prices', '/data/price-list.csv']],
      outPath: 'clean.csv',
      failOnDrift: true,
    })).toBe([
      'datamancer-backend run --recipe monthly-orders.recipe.yaml',
      "--input '/data/orders 2025-02.csv'",
      '--input prices=/data/price-list.csv',
      'clean.csv --fail-on-drift',
    ].join(' \\\n  ').replace('clean.csv --fail', '--out clean.csv --fail'))
  })

  it('quotes shell metacharacters', () => {
    expect(shellQuote("it's $HOME")).toBe(`'it'\\''s $HOME'`)
    expect(shellQuote('')).toBe("''")
    expect(shellQuote('C:/data/x.csv')).toBe('C:/data/x.csv')
  })
})
