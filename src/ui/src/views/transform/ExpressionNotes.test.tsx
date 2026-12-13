import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { savedInRemovedLanguage } from './ExpressionNotes'
import { ExpressionOptions } from './ExpressionOptions'
import { RowOptions } from './RowOptions'
import { makeSpec, stringifyParams, withDefaultExpressionLanguage } from './spec'

const noop = () => {}
const derived = (params: Record<string, string>) => renderToStaticMarkup(<ExpressionOptions op="derived" params={params} updateParam={noop} />)
const filter = (params: Record<string, string>) => renderToStaticMarkup(<RowOptions op="filter_rows" params={params} updateParam={noop} allCols={[]} datasets={{}} datasetId="d" />)

describe('expression fields', () => {
  it('explain SQL and offer no language choice', () => {
    for (const html of [derived({ lang: 'sql' }), filter({ lang: 'sql' })]) {
      expect(html).not.toContain('Expression language')
      expect(html).not.toContain('Classic')
      expect(html).toContain('double quotes name a column')
      expect(html).toContain('an empty value stays empty')
    }
    expect(derived({ lang: 'sql' })).toContain('round(quantity * unit_price, 2)')
    expect(filter({ lang: 'sql' })).toContain('keep drops those rows and remove keeps them')
  })

  it('warn that a step saved without lang was written for the removed language', () => {
    const html = derived({ expression: 'lower(trim(email))' })
    expect(html).toContain('removed classic expression language')
    expect(html).toContain('status = &#x27;paid&#x27;')
    expect(filter({ expression: 'status == "paid"' })).toContain('will not run as it is')
    expect(derived({ lang: 'sql', expression: 'a + 1' })).not.toContain('removed classic')
    expect(derived({})).not.toContain('removed classic') // a new, empty step has nothing to rewrite
  })

  it('detect such steps from the saved params', () => {
    expect(savedInRemovedLanguage({ expression: 'a == 1' })).toBe(true)
    expect(savedInRemovedLanguage({ lang: 'sql', expression: 'a = 1' })).toBe(false)
    expect(savedInRemovedLanguage({ expression: '   ' })).toBe(false)
    expect(savedInRemovedLanguage({})).toBe(false)
  })
})

describe('lang in saved steps', () => {
  it('survives opening and saving a SQL step', () => {
    const opened = stringifyParams({ lang: 'sql', expression: 'qty * price' })
    expect(opened).toEqual({ lang: 'sql', expression: 'qty * price' })
    const saved = makeSpec({ op: 'derived', columns: [], params: opened, enumPairs: [], outputColumn: 'total', aggregations: [] })
    expect(saved.params).toEqual({ lang: 'sql', expression: 'qty * price' })
  })
})

describe('the default for new steps', () => {
  it('is SQL for a new derived or filter step', () => {
    expect(withDefaultExpressionLanguage('derived', {})).toEqual({ lang: 'sql' })
    expect(withDefaultExpressionLanguage('filter_rows', { mode: 'remove' })).toEqual({ mode: 'remove', lang: 'sql' })
  })

  it('never silently marks an existing expression as SQL', () => {
    const old = { expression: 'status == "paid"' }
    expect(withDefaultExpressionLanguage('filter_rows', old)).toBe(old) // it must be rewritten, not relabelled
    const sql = { lang: 'sql', expression: 'a + 1' }
    expect(withDefaultExpressionLanguage('derived', sql)).toBe(sql)
  })

  it('leaves other operations alone', () => {
    const params = { pattern: 'x' }
    expect(withDefaultExpressionLanguage('extract_regex', params)).toBe(params)
    expect(withDefaultExpressionLanguage('sql', {})).toEqual({})
  })
})
