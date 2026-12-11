import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { ContractEditor, draftToSchema } from '../ContractEditor'

describe('ContractEditor', () => {
  it('trims names and splits aliases', () => {
    expect(draftToSchema([{ name: ' name ', type: 'string', required: true, aliases: 'customer_name, , Customer ', maxEmptied: '' }])).toEqual([
      { name: 'name', type: 'string', required: true, aliases: ['customer_name', 'Customer'] },
    ])
  })
  it('keeps an emptied-values limit only when set', () => {
    const [column] = draftToSchema([{ name: 'amount', type: 'float', required: false, aliases: '', maxEmptied: '5' }])
    expect(column.maxEmptied).toBe(5)
  })
  it('renders the contract columns', () => {
    const html = renderToStaticMarkup(
      <ContractEditor
        contract={{ id: 'main', name: 'customers', required: true, fingerprint: {} as never,
          schema: [{ name: 'email', type: 'string', required: true, aliases: ['mail'] }] }}
        onSave={async () => {}}
      />,
    )
    expect(html).toContain('value="email"')
    expect(html).toContain('value="mail"')
    expect(html).toContain('Save contract')
  })
})
