import { expect, installReplaceFromInputFixture, test } from './fixtures'

test('a new join asks about unmatched rows and starts its lookup with the previewed file', async ({ page, backend }) => {
  await page.goto('/')
  await installReplaceFromInputFixture(backend)
  await page.reload()
  await page.getByText('Reviewed product labels (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Apply reviewed product labels by SKU', exact: true }).click()
  const run = page.getByRole('button', { name: 'Run', exact: true })
  await expect(run).toBeEnabled()

  await page.getByRole('button', { name: 'Add step', exact: true }).first().click()
  const draft = page.getByRole('region', { name: 'New step draft' })
  await draft.getByRole('button', { name: 'Combine', exact: true }).click()
  await draft.getByLabel('Join with dataset').selectOption({ label: 'approved.csv' })
  await draft.getByLabel('Key column').selectOption('sku')
  await draft.getByLabel('Or: a new file on every run').fill('lookup')

  const how = draft.getByLabel('Rows without a match')
  const confirm = draft.getByRole('button', { name: 'Confirm step' })
  await expect(how).toHaveValue('')
  await expect(confirm).toBeDisabled()
  await how.selectOption('left')
  await confirm.click()

  await expect(page.getByText('Step saved.')).toBeVisible()
  await expect(run).toBeEnabled()
})
