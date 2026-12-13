import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { examplesFor, ExampleChooser, needsSQLLanguage } from './ExpressionNotes'
import { ExpressionOptions } from './ExpressionOptions'
import { RowOptions } from './RowOptions'
import { makeSpec, stringifyParams, withDefaultExpressionLanguage } from './spec'

const noop = () => {}
const cookbook = [
  { task: 'Round a computed amount', expression: 'round(price * quantity, 2)' },
  { task: 'Keep a date window', expression: "ordered >= DATE '2025-01-01'", filter: true },
  { task: 'Label by threshold', expression: "CASE WHEN qty >= 10 THEN 'big' ELSE 'small' END" },
]
const derived = (params: Record<string, string>) => renderToStaticMarkup(<ExpressionOptions op="derived" params={params} updateParam={noop} />)
const filter = (params: Record<string, string>) => renderToStaticMarkup(<RowOptions op="filter_rows" params={params} updateParam={noop} allCols={[]} datasets={{}} datasetId="d" />)

describe('expression fields', () => {
  it('explain SQL and offer no language choice', () => {
    for (const html of [derived({ lang: 'sql' }), filter({ lang: 'sql' })]) {
      expect(html).not.toContain('Expression language')
      expect(html).toContain('double quotes name a column')
      expect(html).toContain('an empty value stays empty')
    }
    expect(derived({ lang: 'sql' })).toContain('round(quantity * unit_price, 2)')
    expect(filter({ lang: 'sql' })).toContain('keep drops those rows and remove keeps them')
  })

  it('warns only when a configured expression does not declare SQL', () => {
    const message = 'Expression steps require SQL.'
    expect(derived({ expression: 'lower(trim(email))' })).toContain(message)
    expect(filter({ expression: 'a = 1' })).toContain(message)
    expect(derived({ lang: 'sql', expression: 'a + 1' })).not.toContain(message)
    expect(derived({})).not.toContain(message)
  })

  it('detects missing or unsupported language on a configured expression', () => {
    expect(needsSQLLanguage({ expression: 'a = 1' })).toBe(true)
    expect(needsSQLLanguage({ lang: 'invalid', expression: 'a = 1' })).toBe(true)
    expect(needsSQLLanguage({ lang: 'sql', expression: 'a = 1' })).toBe(false)
    expect(needsSQLLanguage({ expression: '   ' })).toBe(false)
    expect(needsSQLLanguage({})).toBe(false)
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
    const missingLanguage = { expression: "status = 'paid'" }
    expect(withDefaultExpressionLanguage('filter_rows', missingLanguage)).toBe(missingLanguage)
    const sql = { lang: 'sql', expression: 'a + 1' }
    expect(withDefaultExpressionLanguage('derived', sql)).toBe(sql)
  })

  it('leaves other operations alone', () => {
    const params = { pattern: 'x' }
    expect(withDefaultExpressionLanguage('extract_regex', params)).toBe(params)
    expect(withDefaultExpressionLanguage('sql', {})).toEqual({})
  })
})

describe('the example chooser', () => {
  it('offers conditions for a filter and values for a derived column', () => {
    expect(examplesFor(cookbook, true).map((item) => item.task)).toEqual(['Keep a date window'])
    expect(examplesFor(cookbook, false).map((item) => item.task)).toEqual(['Round a computed amount', 'Label by threshold'])
  })

  it('renders the matching tasks, and nothing when there are none', () => {
    const html = renderToStaticMarkup(<ExampleChooser filter={false} onPick={noop} items={cookbook} />)
    expect(html).toContain('Insert an example')
    expect(html).toContain('Round a computed amount')
    expect(html).not.toContain('Keep a date window')
    expect(renderToStaticMarkup(<ExampleChooser filter onPick={noop} items={[]} />)).toBe('')
  })
})
