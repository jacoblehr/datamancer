import { expect, installCompareFixture, test } from './fixtures'

/** The compare fixture is test-only: it exercises the flagship legacy/replacement pair without adding a gallery sample. */
test('compare investigation: open finding, correct mapping, rerun, and observe cleared', async ({ page, backend }) => {
  await page.goto('/')
  await installCompareFixture(backend)
  await page.reload()
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()

  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })

  await page.getByText('Compare replacement customers', { exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Different' })).toBeVisible()
  await page.getByRole('row').filter({ hasText: 'balance' }).first().click()
  await expect(page.getByText('Original source rows')).toBeVisible()

  await page.getByRole('button', { name: 'Edit field mapping' }).click()
  await expect(page.getByText('Compare inputs')).toBeVisible()
  await page.getByLabel('Actual expression').nth(1).fill('balance - 25')
  await page.getByRole('button', { name: 'Save step' }).click()
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })
  await page.getByText('Compare replacement customers', { exact: true }).click()
  await expect(page.getByText('Cleared', { exact: true })).toBeVisible()
})
