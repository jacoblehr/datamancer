import { expect, test } from './fixtures'

test('support sample: combine email and chat, then rerun on both next-week files', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: /support response triage/i }).click()
  const inputs = page.getByRole('group', { name: 'Next run inputs' })
  const run = page.getByRole('button', { name: 'Run', exact: true })
  await expect(inputs.getByRole('combobox', { name: 'Primary input', exact: true }).locator('option:checked')).toHaveText(/^email-week-1\.csv/)
  await expect(inputs.getByRole('combobox', { name: 'Reference input chat', exact: true }).locator('option:checked')).toHaveText(/^chat-week-1\.json/)
  await run.click()
  await expect(page.getByText(/3 rows in → 5 out/)).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'SUP-103' })).toContainText('needs_review')
  await expect(page.getByRole('row').filter({ hasText: 'SUP-104' })).toContainText('on_time')

  const email = page.getByRole('combobox', { name: 'Primary input', exact: true })
  const chat = page.getByRole('combobox', { name: 'Reference input chat', exact: true })
  const nextEmail = await email.getByRole('option', { name: /^email-week-2\.csv/ }).getAttribute('value')
  const nextChat = await chat.getByRole('option', { name: /^chat-week-2\.json/ }).getAttribute('value')
  const initialChat = await chat.inputValue()
  const savedInputs = await page.evaluateHandle(() => {
    const shim = window as Window & { __datamancerBackend?: (method: string, path: string, body: unknown) => Promise<unknown> }
    const call = shim.__datamancerBackend
    if (!call) throw new Error('Missing backend test bridge')
    const writes: unknown[] = []
    shim.__datamancerBackend = (method, path, body) => {
      if (method === 'PUT' && /\/workflows\/[^/]+\/inputs$/.test(path)) writes.push(body)
      return call(method, path, body)
    }
    return writes
  })
  await email.selectOption(nextEmail!)
  await chat.selectOption(nextChat!)
  await run.click()
  await expect(page.getByRole('row').filter({ hasText: 'SUP-203' })).toContainText('late')
  await expect(page.getByRole('row').filter({ hasText: 'SUP-205' })).toContainText('needs_review')
  expect(await savedInputs.jsonValue()).toEqual([
    { inputs: { _primary: nextEmail, chat: initialChat } },
    { inputs: { _primary: nextEmail, chat: nextChat } },
  ])
})
