import { expect, test } from './fixtures'

test('support sample: combine email and chat, then rerun on both next-week files', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: /support response triage/i }).click()
  const inputs = page.getByRole('region', { name: 'Next run inputs' })
  const run = page.getByRole('button', { name: 'Run', exact: true })
  await expect(inputs.getByRole('button', { name: 'Primary: email-week-1.csv' })).toBeVisible()
  await expect(inputs.getByRole('button', { name: 'Reference chat: chat-week-1.json' })).toBeVisible()
  await run.click()
  await expect(page.getByText(/3 rows in → 5 out/)).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'SUP-103' })).toContainText('needs_review')
  await expect(page.getByRole('row').filter({ hasText: 'SUP-104' })).toContainText('on_time')

  const email = page.getByRole('combobox', { name: 'Primary input', exact: true })
  const chat = page.getByRole('combobox', { name: 'Reference input chat', exact: true })
  const nextEmail = await email.getByRole('option', { name: /^email-week-2\.csv/ }).getAttribute('value')
  const nextChat = await chat.getByRole('option', { name: /^chat-week-2\.json/ }).getAttribute('value')
  await email.selectOption(nextEmail!)
  await chat.selectOption(nextChat!)
  await run.click()
  await expect(page.getByRole('row').filter({ hasText: 'SUP-203' })).toContainText('late')
  await expect(page.getByRole('row').filter({ hasText: 'SUP-205' })).toContainText('needs_review')
})
