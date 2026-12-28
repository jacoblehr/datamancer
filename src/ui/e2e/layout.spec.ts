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

for (const width of [800, 1024, 1440]) {
  test(`toolbar and data controls do not overlap at ${width}px`, async ({ page, backend }) => {
    void backend
    // The rail open is the tightest the data controls get.
    await page.addInitScript(() => localStorage.setItem('workflow-steps-hidden', '0'))
    await page.goto('/')
    await page.getByRole('button', { name: /migration rehearsal/i }).click()
    await expect(page.getByRole('button', { name: 'Suggest steps' })).toBeVisible()
    await page.setViewportSize({ width, height: 900 })
    // Every control is the top element across its own width: none is covered or clipped.
    const controls = [...await page.getByRole('tablist', { name: 'Data views' }).getByRole('tab').all(),
      ...await page.getByRole('group', { name: 'Panels' }).getByRole('button').all(),
      page.getByRole('button', { name: 'Run', exact: true }), page.getByRole('button', { name: 'Suggest steps' }),
      page.getByRole('textbox', { name: /search/i })]
    for (const control of controls) {
      await expect.poll(() => control.evaluate((el) => {
        const box = el.getBoundingClientRect()
        return el.scrollWidth <= el.clientWidth && [box.left + 3, box.left + box.width / 2, box.right - 3]
          .every((x) => el.contains(document.elementFromPoint(x, box.top + box.height / 2)))
      }), { message: String(control), timeout: 5_000 }).toBe(true)
    }
  })
}

for (const width of [800, 1024]) {
  test(`the step rail can be hidden and shown at ${width}px, and the choice is remembered`, async ({ page, backend }) => {
    void backend
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/')
    await page.getByRole('button', { name: /migration rehearsal/i }).click()
    const main = page.getByRole('main')
    const rail = page.getByRole('button', { name: 'Add step' })
    // Collapsed by default below 1024px only.
    await expect(rail).toHaveCount(width < 1024 ? 0 : 1)
    if (width >= 1024) await page.getByRole('button', { name: 'Hide steps' }).click()
    await expect(rail).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Suggest steps' })).toBeVisible()
    const collapsed = (await main.boundingBox())!.width

    const show = page.getByRole('button', { name: 'Show steps' })
    await show.focus()
    await page.keyboard.press('Enter')
    const hide = page.getByRole('button', { name: 'Hide steps' })
    await expect(hide).toBeFocused()
    await expect(rail).toBeVisible()
    expect(collapsed - (await main.boundingBox())!.width).toBeGreaterThanOrEqual(250)

    await page.reload()
    await page.getByRole('button', { name: /migration rehearsal/i }).first().click()
    await expect(rail).toBeVisible()
  })
}

test('the step preview counts its rows on one line at 1024px', async ({ page, backend }) => {
  void backend
  await page.setViewportSize({ width: 1024, height: 900 })
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await page.getByRole('button', { name: /^1 Trim whitespace/ }).click()
  await expect(page.getByRole('button', { name: 'Hide steps' })).toHaveText('Hide steps', { useInnerText: true })
  const line = page.getByTestId('preview-summary')
  await expect(line).toHaveText(/^39 rows · \d+ changed · 0 new · 0 removed$/)
  expect((await line.boundingBox())!.height).toBeLessThan(24)
  expect(await line.evaluate((el) => el.getBoundingClientRect().right <= el.closest('[role="region"]')!.getBoundingClientRect().right)).toBe(true)
})

test('a sample walkthrough starts with the step rail shown below 1024px until the user chooses', async ({ page, backend }) => {
  void backend
  await page.setViewportSize({ width: 960, height: 900 })
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  const hide = page.getByRole('button', { name: 'Hide steps' })
  await expect(hide).toHaveText('Hide steps', { useInnerText: true })
  await expect(page.getByRole('button', { name: 'Add step' })).toBeVisible()
  await hide.click()
  await page.reload()
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).first().click()
  await expect(page.getByRole('button', { name: 'Show steps' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Add step' })).toHaveCount(0)
})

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
