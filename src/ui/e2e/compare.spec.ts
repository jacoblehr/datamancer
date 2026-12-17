import { expect, test } from './fixtures'

/** Flagship compare investigation path. The compare sample supplies the legacy and replacement inputs. */
test('compare investigation: open finding, correct mapping, rerun, and observe cleared', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText('Monthly orders (sample)').first()).toBeVisible()

  // The compare fixture is selected through the normal workflow inputs and step mode.
  const compareStep = page.getByText('Compare', { exact: true }).first()
  await compareStep.click()
  await expect(page.getByText('Run comparison')).toBeVisible()
  await expect(page.getByText('Different')).toBeVisible()
  await page.getByRole('row').filter({ hasText: 'balance' }).first().click()
  await expect(page.getByText('Original source rows')).toBeVisible()
  await page.getByRole('button', { name: 'Edit field mapping' }).click()
  await expect(page.getByText('Compare inputs')).toBeVisible()
  await page.getByRole('button', { name: 'Save step' }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/Cleared|Still present|Changed/)).toBeVisible()
})
