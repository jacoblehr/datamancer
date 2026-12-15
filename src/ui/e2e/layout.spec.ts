import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

async function openSampleAndRun(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
}

for (const viewport of [{ width: 1280, height: 800 }, { width: 1440, height: 900 }]) {
  test(`core controls fit at ${viewport.width}×${viewport.height} with an inspector open`, async ({ page, backend }) => {
    void backend
    await page.setViewportSize(viewport)
    await openSampleAndRun(page)
    await page.getByRole('button', { name: 'Runs' }).click()
    await expect(page.getByText('Latest run')).toBeVisible()

    // The pager stays on one line.
    const pager = page.getByRole('button', { name: 'First page' }).locator('..')
    expect((await pager.boundingBox())!.height).toBeLessThan(48)

    // The label naming the point in the workflow is not cut off.
    const label = page.getByText('Result of all steps', { exact: true })
    await expect(label).toBeVisible()
    expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)

    // Toasts sit above the run bar instead of covering it.
    const runBar = page.getByText('Succeeded', { exact: true }).last()
    const toast = page.getByRole('status').filter({ hasText: 'Run complete' }).first()
    if (await toast.isVisible()) {
      const [bar, note] = [(await runBar.boundingBox())!, (await toast.boundingBox())!]
      expect(note.y + note.height).toBeLessThanOrEqual(bar.y)
    }
    // The toolbar's view tabs do not overlap the step count or the actions.
    const tabs = (await page.getByRole('tablist', { name: 'Data views' }).boundingBox())!
    const exportButton = (await page.getByTitle('Export the data shown').boundingBox())!
    expect(tabs.x + tabs.width).toBeLessThanOrEqual(exportButton.x)
    await page.screenshot({ path: `test-results/layout-${viewport.width}.png` })
  })
}

test('charts follow the light theme', async ({ page, backend }) => {
  void backend
  await page.addInitScript(() => localStorage.setItem('refinery-theme', 'light'))
  await openSampleAndRun(page)
  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(page.locator('svg.recharts-surface').first()).toBeAttached()
  await page.waitForTimeout(1500)
  await page.screenshot({ path: 'test-results/charts-light.png' })
  // No chart surface keeps the dark theme's tooltip or grid colours.
  const darkFills = await page.locator('svg [fill="#1a1d27"], svg [stroke="#1e2130"]').count()
  expect(darkFills).toBe(0)
})
