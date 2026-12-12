import { resolve } from 'node:path'
import { expect, test } from './fixtures'

// Regenerates the README screenshots in docs/screenshots:
//   UPDATE_SCREENSHOTS=1 npm run e2e -- screenshots
const docs = (name: string) => resolve(import.meta.dirname, '../../../docs/screenshots', name)

test.skip(!process.env.UPDATE_SCREENSHOTS, 'set UPDATE_SCREENSHOTS=1 to regenerate docs/screenshots')

test('README screenshots', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await expect(page.getByText('More samples')).toBeVisible()
  await expect(page.getByText('Statement reconciliation')).toBeVisible()
  await page.screenshot({ path: docs('sample-gallery.png') })

  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
  // Let the run toast expire so it doesn't cover the screenshot.
  await expect(page.getByRole('status').filter({ hasText: 'Run complete' })).toHaveCount(0, { timeout: 15_000 })
  await page.screenshot({ path: docs('workflow.png') })

  await page.getByRole('button', { name: 'Automate' }).click()
  await page.getByPlaceholder('/path/to/inbox').first().fill('/tmp/refinery-demo/inbox')
  await page.getByRole('radio', { name: /On a schedule/ }).check()
  await page.screenshot({ path: docs('automation.png') })
})

test('recipe versions screenshot', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

  await page.getByRole('button', { name: /^1 Trim whitespace/ }).click()
  await page.getByRole('button', { name: 'Rename step' }).click()
  const name = page.locator('input:focus')
  await name.fill('Trim customer whitespace')
  await name.press('Enter')
  await expect(page.getByText('Trim customer whitespace', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: 'Recipe' }).click()
  const versions = page.getByRole('region', { name: 'Versions' })
  await versions.getByRole('button', { name: /Compare version/ }).first().click()
  const diff = page.getByRole('dialog', { name: /Version .*current/ })
  const change = diff.getByText(/Trim customer whitespace/)
  await change.scrollIntoViewIfNeeded()
  await expect(change).toBeInViewport()
  await page.screenshot({ path: docs('recipe-versions.png') })
})
