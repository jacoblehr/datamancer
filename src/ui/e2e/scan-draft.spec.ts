import { expect, test } from './fixtures'

// Draft from scan: the dialog proposes steps from the issue scan, previews
// them, and adds the chosen ones to the workflow as normal steps.
test('draft from scan: propose, preview, add', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  await page.getByRole('button', { name: 'Draft from scan' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('Draft from scan').first()).toBeVisible()
  await page.screenshot({ path: 'test-results/scan-draft-1-dialog.png' })

  // The sample already trims, validates and dedups; the draft recognises that
  // and proposes none of it again by default.
  await expect(dialog.getByText('(already in this workflow)').first()).toBeVisible()
  await expect(dialog.getByRole('checkbox', { checked: true })).toHaveCount(0)
  await dialog.getByRole('checkbox').first().check()

  // Add stays disabled until the selection has been previewed.
  const add = dialog.getByRole('button', { name: /^Add selected/ })
  await expect(add).toBeDisabled()
  await dialog.getByRole('button', { name: 'Preview selected' }).click()
  await expect(dialog.getByText(/changed rows in the first 20 rows/).first()).toBeVisible()
  await expect(add).toBeEnabled()
  await add.click()

  await expect(dialog).toBeHidden()
  await expect(page.getByText('Added 1 step')).toBeVisible()
  await page.screenshot({ path: 'test-results/scan-draft-2-added.png' })
})
