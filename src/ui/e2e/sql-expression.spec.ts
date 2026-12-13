import { expect, test } from './fixtures'

// Typed SQL expressions in the editor: choose the language, preview a
// computed column against the real engine, and save the step.
test('a derived column with a typed SQL expression: choose, preview, save', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  // A new step opens in the editor, after the sample's last step (amounts are numbers by then).
  await page.getByRole('button', { name: 'Add step' }).last().click()
  await page.getByRole('button', { name: 'Advanced', exact: true }).click()
  await page.getByRole('button', { name: 'New column from expression' }).click()

  // A new step defaults to SQL; the classic language is legacy and still selectable.
  const language = page.locator('select').filter({ has: page.locator('option', { hasText: 'SQL (typed' }) })
  await expect(language).toHaveValue('sql')
  await expect(page.getByText(/an empty value stays empty/)).toBeVisible()

  await page.getByPlaceholder('round(quantity * unit_price, 2)').fill('round(amount * 1.2, 2)')
  await page.getByPlaceholder('new column name').fill('amount_with_tax')
  await page.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(page.getByText(/amount_with_tax/).first()).toBeVisible()

  await page.getByRole('button', { name: 'Save step' }).click()
  await expect(page.getByText('Step saved.')).toBeVisible()
  await expect(page.getByText(/^amount_with_tax = round\(/).first()).toBeVisible()

  // A disallowed function is refused with a message, not run.
  await page.getByRole('button', { name: 'Add step' }).last().click()
  await page.getByRole('button', { name: 'Advanced', exact: true }).click()
  await page.getByRole('button', { name: 'New column from expression' }).last().click()
  await page.getByPlaceholder('round(quantity * unit_price, 2)').fill('random()')
  await page.getByPlaceholder('new column name').fill('noise')
  await page.getByRole('button', { name: 'Preview', exact: true }).click()
  await expect(page.getByText(/"random" is not allowed/).first()).toBeVisible()
  await expect(page.getByText('14 steps').first()).toBeVisible() // the second step exists but was not saved as valid
})

// Saved steps keep the language they were saved with: the sample's classic
// filter must open as legacy, not be silently switched to SQL.
test('an existing classic step opens as legacy and is not changed', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByText('Remove test orders').first().click()
  const language = page.locator('select').filter({ has: page.locator('option', { hasText: 'SQL (typed' }) })
  await expect(language).toHaveValue('')
  await expect(page.getByText(/Legacy: kept exactly as it was/)).toBeVisible()
  await expect(page.getByPlaceholder('status == "active"')).toHaveValue('status == "test"')
})
