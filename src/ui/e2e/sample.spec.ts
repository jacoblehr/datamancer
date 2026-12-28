import { expect, test } from './fixtures'

// The Phase 7 promise: a new user opens the sample, runs January, runs the
// next month's file and sees what changed, and copies a headless command,
// without reading docs.
test('sample walkthrough: open, run, rerun on next month, headless command', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()

  // The workflow opens on the sample with its steps listed.
  await expect(page.getByText('Monthly orders (sample)').first()).toBeVisible()
  await expect(page.getByText('Trim whitespace', { exact: true })).toBeVisible()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-1-workflow.png' })

  // Run January.
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded')).toBeVisible()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
  // With nothing to investigate, focus returns to Run.
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeFocused()
  await page.screenshot({ path: 'test-results/walkthrough-2-run.png' })

  // Switching the primary file doesn't silently switch a named reference.
  const inputs = page.getByRole('group', { name: 'Next run inputs' })
  const inputSelect = inputs.getByRole('combobox', { name: 'Primary input', exact: true })
  const prices = inputs.getByRole('combobox', { name: 'Reference input prices' })
  await expect(inputSelect.locator('option:checked')).toHaveText(/^orders-2025-01\.csv/)
  await expect(prices.locator('option:checked')).toHaveText(/^price-list\.csv/)
  const februaryOrders = await inputSelect.getByRole('option', { name: /^orders-2025-02\.csv/ }).getAttribute('value')
  await inputSelect.selectOption(februaryOrders!)
  await expect(inputSelect.locator('option:checked')).toHaveText(/^orders-2025-02\.csv/)
  await expect(prices.locator('option:checked')).toHaveText(/^price-list\.csv/)
  const februaryPrices = await prices.getByRole('option', { name: /^price-list-2025-02\.csv/ }).getAttribute('value')
  await prices.selectOption(februaryPrices!)
  await expect(prices.locator('option:checked')).toHaveText(/^price-list-2025-02\.csv/)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/43 rows in → 31 out/)).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-3-next-month.png' })

  // Review what changed: the drift summary opens the run's input changes.
  await page.getByText(/\d+ input changes?/).click()
  await page.waitForTimeout(1000)
  await page.screenshot({ path: 'test-results/walkthrough-4-changes.png' })

  // Copy a working headless command from the Recipe panel.
  await page.getByRole('button', { name: 'Recipe', exact: true }).click()
  await expect(page.getByText(/datamancer-backend run/).first()).toBeVisible()
  await page.screenshot({ path: 'test-results/walkthrough-5-recipe.png' })

  // March cannot start. Recovery takes the user to the correct input without changing either selection.
  await page.getByRole('button', { name: 'Close Recipe', exact: true }).click()
  const marchOrders = await inputSelect.getByRole('option', { name: /^orders-2025-03-missing-sku\.csv/ }).getAttribute('value')
  await inputSelect.selectOption(marchOrders!)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Input: orders-2025-03-missing-sku.csv')).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: /sku/i })).toBeVisible()
  await expect(page.getByText(/This run did not start/)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Columns need attention' })).toBeFocused()
  await expect(page.getByRole('button', { name: /^Confirm/ })).toHaveCount(0)
  await page.getByRole('button', { name: 'Choose another input' }).click()
  await expect(inputSelect).toBeFocused()
  await expect(inputSelect).toHaveValue(marchOrders!)
  await inputSelect.selectOption(februaryOrders!)
  await expect(prices.locator('option:checked')).toHaveText(/^price-list-2025-02\.csv/)
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()

  // A bad reference focuses the reference selector, not the primary one.
  await prices.selectOption(marchOrders!)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Columns need attention · price list' })).toBeFocused()
  await page.getByRole('button', { name: 'Choose another input' }).click()
  await expect(prices).toBeFocused()
  await expect(inputSelect).toHaveValue(februaryOrders!)
})
