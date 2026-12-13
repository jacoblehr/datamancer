import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ExpressionOptions } from './ExpressionOptions'
import { RowOptions } from './RowOptions'
import { makeSpec, stringifyParams } from './spec'

const noop = () => {}

describe('expression language selector', () => {
  it('offers the choice for derived columns and filters, defaulting to the classic language', () => {
    const derived = renderToStaticMarkup(<ExpressionOptions op="derived" params={{}} updateParam={noop} />)
    expect(derived).toContain('Expression language')
    expect(derived).toContain('Classic expressions compare as text')
    expect(derived).toContain('placeholder="lower(email)"')
    const filter = renderToStaticMarkup(<RowOptions op="filter_rows" params={{}} updateParam={noop} allCols={[]} datasets={{}} datasetId="d" />)
    expect(filter).toContain('Expression language')
    expect(filter).toContain('Rows where this is truthy.')
  })

  it('explains the typed rules when SQL is chosen', () => {
    const derived = renderToStaticMarkup(<ExpressionOptions op="derived" params={{ lang: 'sql' }} updateParam={noop} />)
    expect(derived).toContain('an empty value stays empty')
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
