import { expect, test } from './fixtures'

// The Phase 7 promise: a new user opens the sample, runs January, runs the
// next month's file and sees what changed, and copies a headless command,
// without reading docs.
test('sample walkthrough: open, run, rerun on next month, headless command', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()

  // The workflow opens on the sample with its steps listed.
  await expect(page.getByText('Monthly orders (sample)').first()).toBeVisible()
  await expect(page.getByText('Trim whitespace', { exact: true })).toBeVisible()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-1-workflow.png' })

  // Run January.
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded')).toBeVisible()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-2-run.png' })

  // Run next month's file: pick it as the input and run again.
  const inputSelect = page.locator('select').filter({ has: page.locator('option', { hasText: 'orders-2025-02.csv' }) }).first()
  await inputSelect.selectOption({ label: (await inputSelect.locator('option', { hasText: 'orders-2025-02.csv' }).textContent()) ?? '' })
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/43 rows in → 31 out/)).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-3-next-month.png' })

  // Review what changed: the drift summary opens the run's input changes.
  await page.getByText(/\d+ input changes?/).click()
  await page.waitForTimeout(1000)
  await page.screenshot({ path: 'test-results/walkthrough-4-changes.png' })

  // Copy a working headless command from the Recipe panel.
  await page.getByRole('button', { name: 'Recipe' }).click()
  await expect(page.getByText(/refinery-backend run/).first()).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-5-recipe.png' })
})
