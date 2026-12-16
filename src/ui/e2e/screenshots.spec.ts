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
  // Wait for the data view to settle on the result, not the run bar alone.
  await expect(page.getByRole('button', { name: 'Result', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText(/^Rows 1-30 of 30/)).toBeVisible()
  await expect(page.getByText('Updating…')).toHaveCount(0)
  await page.screenshot({ path: docs('workflow.png') })

  await page.getByRole('button', { name: 'Automate' }).click()
  await page.getByPlaceholder('/path/to/inbox').first().fill('/tmp/datamancer-demo/inbox')
  await page.screenshot({ path: docs('automation.png') })
})
