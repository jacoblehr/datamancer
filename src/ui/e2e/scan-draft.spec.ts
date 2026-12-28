import { expect, test } from './fixtures'

// Suggest steps: the dialog proposes steps from the issue scan, previews
// them, and adds the chosen ones to the workflow as normal steps.
test('suggest steps: propose, preview, add', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  await page.getByRole('button', { name: 'Suggest steps' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('Suggest steps').first()).toBeVisible()
  await page.screenshot({ path: 'test-results/scan-draft-1-dialog.png' })

  // The sample already trims, validates and dedups; the draft recognises that,
  // says there is nothing new, and keeps those steps folded away, unticked.
  await expect(dialog.getByText(/Nothing new to add/)).toBeVisible()
  await dialog.getByText(/^Already in this workflow \(\d+\)$/).click()
  await expect(dialog.getByText('(already in this workflow)').first()).toBeVisible()
  await expect(dialog.getByRole('checkbox', { checked: true })).toHaveCount(0)
  await dialog.getByRole('checkbox').first().check()

  // Add stays disabled until the selection has been previewed.
  const add = dialog.getByRole('button', { name: /^Add selected/ })
  await expect(add).toBeDisabled()
  await dialog.getByRole('button', { name: 'Preview selected' }).click()
  await expect(dialog.getByText(/changed rows.* across the whole dataset/).first()).toBeVisible()
  await expect(add).toBeEnabled()
  await add.click()

  await expect(dialog).toBeHidden()
  await expect(page.getByText('Added 1 step')).toBeVisible()
  await page.screenshot({ path: 'test-results/scan-draft-2-added.png' })
})
