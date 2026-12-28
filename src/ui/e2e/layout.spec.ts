import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

async function openSampleAndRun(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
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
    const pager = page.getByRole('status').filter({ hasText: /^Rows 1-30 of 30/ }).locator('..')
    expect((await pager.boundingBox())!.height).toBeLessThan(48)

    // The label naming the point in the workflow is not cut off.
    const label = page.getByText('Result of all steps', { exact: true })
    await expect(label).toBeVisible()
    expect(await label.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)

    // The run bar reports the run; no toast repeats it over the data.
    await expect(page.locator('[role="status"]').filter({ hasText: 'Run complete' })).toHaveCount(0)
    // The toolbar's view tabs do not overlap the panel toggles.
    const tabs = (await page.getByRole('tablist', { name: 'Data views' }).boundingBox())!
    const panels = (await page.getByRole('group', { name: 'Panels' }).boundingBox())!
    expect(tabs.x + tabs.width).toBeLessThanOrEqual(panels.x)
    await page.screenshot({ path: `test-results/layout-${viewport.width}.png` })
  })
}

test('charts follow the light theme', async ({ page, backend }) => {
  void backend
  await page.addInitScript(() => localStorage.setItem('datamancer-theme', 'light'))
  await openSampleAndRun(page)
  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(page.locator('svg.recharts-surface').first()).toBeAttached()
  await page.waitForTimeout(1500)
  await page.screenshot({ path: 'test-results/charts-light.png' })
  // No chart surface keeps the dark theme's tooltip or grid colours.
  const darkFills = await page.locator('svg [fill="#1a1d27"], svg [stroke="#1e2130"]').count()
  expect(darkFills).toBe(0)
})

for (const dense of [true, false]) {
  test(`cell text is vertically centred in ${dense ? 'compact' : 'roomy'} rows`, async ({ page, backend }) => {
    void backend
    await page.addInitScript((d) => localStorage.setItem('grid-dense', String(d)), dense)
    await page.goto('/')
    await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
    await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
    const offsets = await page.evaluate(() => {
      const centre = (r: DOMRect) => (r.top + r.bottom) / 2
      const textCentre = (el: Element) => { const range = document.createRange(); range.selectNodeContents(el); return centre(range.getBoundingClientRect()) }
      const row = document.querySelector('[data-cell-id="2::customer"]')!.closest('tr')!
      const rowCentre = centre(row.getBoundingClientRect())
      const cellText = row.querySelector('[data-cell-id="2::customer"] span')!
      const rowNumber = row.querySelector('td .grid-row-label span:last-child')!
      return [textCentre(cellText) - rowCentre, textCentre(rowNumber) - rowCentre]
    })
    for (const offset of offsets) expect(Math.abs(offset)).toBeLessThanOrEqual(1)
  })
}
