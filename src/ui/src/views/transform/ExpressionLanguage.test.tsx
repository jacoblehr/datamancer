import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ExpressionOptions } from './ExpressionOptions'
import { RowOptions } from './RowOptions'
import { makeSpec, stringifyParams, withDefaultExpressionLanguage } from './spec'

const noop = () => {}

describe('expression language selector', () => {
  it('shows a saved step with no language as the legacy classic language', () => {
    const derived = renderToStaticMarkup(<ExpressionOptions op="derived" params={{ expression: 'lower(email)' }} updateParam={noop} />)
    expect(derived).toContain('Expression language')
    expect(derived).toContain('Classic (legacy)')
    expect(derived).toContain('Legacy: kept exactly as it was')
    expect(derived).toContain('placeholder="lower(email)"')
    const filter = renderToStaticMarkup(<RowOptions op="filter_rows" params={{ expression: 'a == 1' }} updateParam={noop} allCols={[]} datasets={{}} datasetId="d" />)
    expect(filter).toContain('Legacy: kept exactly as it was')
    expect(filter).toContain('Rows where this is truthy.')
  })

  it('lists SQL first', () => {
    const html = renderToStaticMarkup(<ExpressionOptions op="derived" params={{ lang: 'sql' }} updateParam={noop} />)
    expect(html.indexOf('SQL (typed')).toBeLessThan(html.indexOf('Classic (legacy)'))
  })

  it('explains the typed rules when SQL is chosen', () => {
    const derived = renderToStaticMarkup(<ExpressionOptions op="derived" params={{ lang: 'sql' }} updateParam={noop} />)
    expect(derived).toContain('an empty value stays empty')
    expect(derived).toContain('double quotes name a column')
    expect(derived).toContain('round(quantity * unit_price, 2)')
    const filter = renderToStaticMarkup(<RowOptions op="filter_rows" params={{ lang: 'sql' }} updateParam={noop} allCols={[]} datasets={{}} datasetId="d" />)
    expect(filter).toContain('keep drops those rows and remove keeps them')
  })

  it('does not show the selector for other operations', () => {
    expect(renderToStaticMarkup(<ExpressionOptions op="sql" params={{}} updateParam={noop} />)).not.toContain('Expression language')
  })
})

describe('lang in saved steps', () => {
  it('survives opening and saving a step, and choosing Classic removes it', () => {
    const opened = stringifyParams({ lang: 'sql', expression: 'qty * price' })
    expect(opened).toEqual({ lang: 'sql', expression: 'qty * price' })
    const saved = makeSpec({ op: 'derived', columns: [], params: opened, enumPairs: [], outputColumn: 'total', aggregations: [] })
    expect(saved.params).toEqual({ lang: 'sql', expression: 'qty * price' })
    const classic = makeSpec({ op: 'derived', columns: [], params: { ...opened, lang: '' }, enumPairs: [], outputColumn: 'total', aggregations: [] })
    expect(classic.params).toEqual({ expression: 'qty * price' })
  })
})

describe('the default language for new steps', () => {
  it('is SQL for a new derived or filter step', () => {
    expect(withDefaultExpressionLanguage('derived', {})).toEqual({ lang: 'sql' })
    expect(withDefaultExpressionLanguage('filter_rows', { mode: 'remove' })).toEqual({ mode: 'remove', lang: 'sql' })
  })

  it('never changes a step that already has an expression or a language', () => {
    const classic = { expression: 'status == "paid"' }
    expect(withDefaultExpressionLanguage('filter_rows', classic)).toBe(classic) // omitted lang keeps meaning classic
    const chosen = { lang: '' }
    expect(withDefaultExpressionLanguage('derived', chosen)).toBe(chosen)
    const sql = { lang: 'sql', expression: 'a + 1' }
    expect(withDefaultExpressionLanguage('derived', sql)).toBe(sql)
  })

  it('leaves other operations alone', () => {
    const params = { pattern: 'x' }
    expect(withDefaultExpressionLanguage('extract_regex', params)).toBe(params)
    expect(withDefaultExpressionLanguage('sql', {})).toEqual({})
  })
})
