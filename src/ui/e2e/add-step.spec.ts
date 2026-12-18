import { expect, test } from './fixtures'

// Adding a step is exploratory: closing the editor before choosing an
// operation must not leave a blank step that breaks the workflow.
test('an unconfigured new step is discarded when the editor closes', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await expect(page.getByText('12 enabled of 12')).toBeVisible()

  await page.getByRole('button', { name: 'Add step' }).first().click()
  await expect(page.getByText('Not configured yet')).toBeVisible()
  await page.keyboard.press('Escape')

  await expect(page.getByText('Not configured yet')).toHaveCount(0)
  await expect(page.getByText('12 enabled of 12')).toBeVisible()
  await expect(page.getByText('Could not compute the data at this point')).toHaveCount(0)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
})
