import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { examplesFor, ExampleChooser } from './ExpressionNotes'
import { ExpressionOptions } from './ExpressionOptions'
import { RowOptions } from './RowOptions'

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
    for (const html of [derived({}), filter({})]) {
      expect(html).not.toContain('Expression language')
      expect(html).toContain('double quotes name a column')
      expect(html).toContain('an empty value stays empty')
    }
    expect(derived({})).toContain('round(quantity * unit_price, 2)')
    expect(filter({})).toContain('keep drops those rows and remove keeps them')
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

it('leaves out examples that would empty unreadable text in a comparison', () => {
  const items = ['TRY_CAST(amount AS DOUBLE)', "CAST(try_strptime(raw, '%d/%m/%Y') AS DATE)", 'trim(name)'].map((expression) => ({ task: expression, expression }))
  expect(examplesFor(items, false, true).map((item) => item.expression)).toEqual(['trim(name)'])
  expect(examplesFor(items, false)).toHaveLength(3)
})
