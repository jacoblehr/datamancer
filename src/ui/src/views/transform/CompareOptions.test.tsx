import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vitest'
import { CompareOptions, compareParamsPatch } from './CompareOptions'

vi.mock('../../store/datasetStore', () => ({
  useDatasetStore: () => ({ datasets: {
    expected: { id: 'expected', name: 'Expected', columns: [{ name: 'id' }, { name: 'amount' }], rowCount: 2 },
    actual: { id: 'actual', name: 'Actual', columns: [{ name: 'external_id' }, { name: 'amount' }], rowCount: 2 },
  } }),
}))

describe('CompareOptions', () => {
  it('renders named input, key pair and field mapping controls', () => {
    const html = renderToStaticMarkup(<CompareOptions datasetId="expected" step={{ id: 'compare', type: 'transform', name: 'Compare', enabled: true, position: 0, config: { op: 'compare', params: { input: 'actual', keys: [{ expected: 'id', actual: 'external_id' }], fields: [{ expected: 'amount', actual: 'amount' }] } } }} onUpdateStep={vi.fn()} />)
    expect(html).toContain('Named actual input')
    expect(html).toContain('Expected key 1')
    expect(html).toContain('Actual field 1')
    expect(html).toContain('Save step')
  })

  it('shows empty-row actions, read-only reference steps, and accessible save states', () => {
    const html = renderToStaticMarkup(<CompareOptions datasetId="expected" step={{ id: 'compare', type: 'transform', name: 'Compare', enabled: true, position: 0, config: { op: 'compare', params: { input: 'actual', keys: [], fields: [], reference_steps: [{ op: 'trim' }] } } }} onUpdateStep={vi.fn()} />)
    expect(html).toContain('Add key')
    expect(html).toContain('Add mapping')
    expect(html).toContain('Reference steps (read-only)')
    expect(html).toContain('role="status"')
  })

  it('patches rendered values without dropping reference_steps or future params', () => {
    const original = { input: 'actual', keys: [{ expected: 'id', actual: 'external_id', future: 'keep' }], fields: [{ expected: 'amount', actual: 'amount' }], reference_steps: [{ op: 'trim', column: 'name' }], timezone: 'UTC', future_flag: true }
    const patched = compareParamsPatch(original, { input: 'new-actual', keys: [{ ...original.keys[0], normalization: 'trim' }], fields: original.fields, ignore: [], includeMatches: true, failOn: [] })
    expect(patched).toMatchObject({ input: 'new-actual', reference_steps: original.reference_steps, timezone: 'UTC', future_flag: true })
    expect(patched.keys?.[0]).toMatchObject({ future: 'keep', normalization: 'trim' })
  })

  it('removes cleared editable values while preserving unknown params', () => {
    const original = {
      input: 'actual',
      keys: [{ expected: 'id', actual: 'external_id', normalization: 'trim', cast: 'VARCHAR', unknown: 'keep' }],
      fields: [{ expected: 'amount', actual: 'amount', absolute: 1, relative: 0.1, expected_expression: 'amount + 1', actual_expression: 'amount' }],
      reference_steps: [{ op: 'trim' }],
      unrecognized: 'keep',
    }
    const patched = compareParamsPatch(original, { input: 'actual', keys: [{ expected: 'id', actual: 'external_id', normalization: '', cast: '', unknown: 'keep' }], fields: [{ expected: 'amount', actual: 'amount', absolute: '', relative: '', expected_expression: '', actual_expression: '' }], ignore: [], includeMatches: false, failOn: [] })
    expect(patched.keys?.[0]).not.toHaveProperty('normalization')
    expect(patched.keys?.[0]).not.toHaveProperty('cast')
    expect(patched.fields?.[0]).not.toHaveProperty('absolute')
    expect(patched.fields?.[0]).not.toHaveProperty('relative')
    expect(patched.fields?.[0]).not.toHaveProperty('expected_expression')
    expect(patched.fields?.[0]).not.toHaveProperty('actual_expression')
    expect(patched.keys?.[0]).toHaveProperty('unknown', 'keep')
    expect(patched).toMatchObject({ reference_steps: original.reference_steps, unrecognized: 'keep' })
  })

  it('saves typed tolerances as numbers and refuses other text', () => {
    const patch = (absolute: unknown, relative: unknown = '') => compareParamsPatch({}, { input: 'actual', keys: [{ expected: 'id', actual: 'id' }], fields: [{ expected: 'amount', actual: 'amount', absolute, relative }], ignore: [], includeMatches: false, failOn: [] }).fields?.[0]
    expect(patch('0.05', ' 1e-3 ')).toMatchObject({ absolute: 0.05, relative: 0.001 })
    expect(patch('0.')).toMatchObject({ absolute: 0 })
    expect(patch('  ')).not.toHaveProperty('absolute')
    for (const bad of ['0,05', '-1', 'abc', 'Infinity', '1e999', '0x10']) {
      expect(() => patch(bad)).toThrow('absolute tolerance must be a number')
    }
  })

  it('does not serialize UI-only automatic field markers', () => {
    const patched = compareParamsPatch({ reference_steps: [{ op: 'trim' }] }, { input: 'actual', keys: [{ expected: 'id', actual: 'id' }], fields: [{ expected: 'amount', actual: 'amount', __automatic: true }], ignore: [], includeMatches: false, failOn: [] })
    expect(patched.fields?.[0]).not.toHaveProperty('__automatic')
  })
})
