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

  // The bottom run bar opens the persisted compare run without changing the selected step.
  await expect(page.getByRole('button', { name: 'Open findings' })).toHaveCount(2)
  await page.getByRole('button', { name: 'Open findings' }).nth(1).click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()

  // The compare-step badge is an equivalent entry point with the same run/step context.
  await page.getByRole('button', { name: 'Open findings' }).first().click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()

  // The runs inspector exposes the same eligible historical run action.
  await page.getByRole('button', { name: 'Runs' }).click()
  await expect(page.getByRole('heading', { name: 'History' })).toBeVisible()
  await page.getByRole('button', { name: 'Open findings' }).last().click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()

  await page.getByRole('button', { name: /Compare replacement customers/ }).click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Different' })).toBeVisible()
  await page.getByRole('row').filter({ hasText: 'balance' }).first().click()
  const sourceDrawer = page.getByRole('dialog', { name: 'Original source rows' })
  await expect(page.getByText('Original source rows')).toBeVisible()
  await expect(sourceDrawer).toContainText('12500')
  await expect(sourceDrawer).toContainText('150.00')
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first().getByText('Different', { exact: true })).toBeVisible()
  await expect(page.getByText('Source rows could not be loaded', { exact: true })).toHaveCount(0)

  await page.getByRole('button', { name: 'Edit field mapping' }).click()
  await expect(page.getByText('Compare inputs')).toBeVisible()
  await page.getByLabel('Actual expression').nth(1).fill('balance - 25')
  await page.getByRole('button', { name: 'Save step' }).click()
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await page.getByRole('contentinfo').getByRole('button', { name: 'Open findings' }).click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()
  await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })
  await page.getByRole('contentinfo').getByRole('button', { name: 'Open findings' }).click()
  await expect(page.getByText('No findings for this run')).toBeVisible({ timeout: 30_000 })
  await expect(page.getByText('Cleared', { exact: true })).toBeVisible()

  // An unrelated global rerun must not inherit the old finding origin.
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })
  await page.getByRole('contentinfo').getByRole('button', { name: 'Open findings' }).click()
  await expect(page.getByText('No findings for this run')).toBeVisible({ timeout: 30_000 })
  await expect(page.getByText('Cleared', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Still present', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Changed', { exact: true })).toHaveCount(0)

  // History must reopen the original immutable run, and step navigation must keep it selected.
  const history = page.getByRole('heading', { name: 'History' })
  if (!(await history.isVisible())) await page.getByRole('button', { name: 'Runs', exact: true }).click()
  await expect(history).toBeVisible()
  await page.locator('section[aria-labelledby="run-history"]').getByRole('button', { name: 'Open findings' }).last().click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()
  await page.getByRole('button', { name: /Compare replacement customers/ }).click()
  await expect(page.getByRole('heading', { name: 'Run comparison' })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first()).toContainText('125')
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first()).toContainText('150')
  await expect(page.getByText('First run, nothing to compare against')).toBeVisible()
  await expect(page.getByText('Cleared', { exact: true })).toHaveCount(0)
})
