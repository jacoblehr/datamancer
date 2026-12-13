import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

async function activate(control: Locator) {
  await control.focus()
  await control.press('Enter')
}

async function openOrders(page: Page) {
  await page.goto('/')
  await activate(page.getByRole('button', { name: 'Open sample' }).first())
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
}

for (const { width, height, theme } of [
  { width: 1280, height: 800, theme: 'light' },
  { width: 1440, height: 900, theme: 'dark' },
]) {
  test(`keyboard workbench and filtering at ${width}×${height} (${theme})`, async ({ page, backend }) => {
    void backend
    await page.setViewportSize({ width, height })
    await page.addInitScript((theme) => localStorage.setItem('refinery-theme', theme), theme)
    await openOrders(page)

    const table = page.getByRole('region', { name: /^Data table/ })
    await table.focus()
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('Enter')
    const detail = page.getByRole('dialog', { name: 'order_id' })
    await expect(detail.getByRole('region', { name: 'Full cell value' })).toHaveText('ORD-1001')
    await page.keyboard.press('Escape')
    await expect(table).toBeFocused()

    await page.keyboard.press('Control+f')
    const search = page.getByRole('textbox', { name: 'Search all rows' })
    await expect(search).toBeFocused()
    await search.pressSequentially('ORD-1036')
    await expect(page.getByText(/^Matches 1-1 of 1/)).toBeVisible()
    await expect(table.getByText('ORD-1036', { exact: true })).toBeVisible()
    await search.press('End')
    await search.pressSequentially(' absent')
    await expect(page.getByText('No rows match the current filters')).toBeVisible()
    await activate(page.getByRole('button', { name: 'Clear filters', exact: true }))
    await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()

    const filter = page.getByRole('button', { name: 'Filter order_id' })
    await activate(filter)
    await expect(page.getByRole('textbox', { name: 'Search values' })).toBeFocused()
    await expect(page.getByText(/Common values and values on this page/)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(filter).toBeFocused()

    await activate(page.getByRole('tab', { name: 'Profile' }))
    await expect(page.getByRole('combobox', { name: 'Sort columns' })).toBeVisible()
    const findColumn = page.getByRole('textbox', { name: 'Find column' })
    await findColumn.pressSequentially('email')
    await expect(page.getByRole('button', { name: /^email .*uniq/ })).toBeVisible()

    await activate(page.getByRole('button', { name: /^1 Trim whitespace/ }))
    await expect(page.getByRole('tab', { name: 'Edit step' })).toHaveAttribute('aria-selected', 'true')
    await activate(page.getByRole('button', { name: 'Rows', exact: true }))
    const expression = page.getByRole('textbox', { name: 'Filter expression' })
    await expect(expression).toBeVisible()
    await expect(page.getByRole('combobox', { name: 'Mode' })).toBeVisible()
    await expression.pressSequentially("order_id <> 'ORD-1001'") // new steps use SQL: text in single quotes
    const save = page.getByRole('button', { name: 'Save step', exact: true })
    await expect(save).toBeEnabled()
    await activate(save)
    await expect(page.getByRole('button', { name: 'Saved', exact: true })).toBeVisible()
    await page.screenshot({ path: `test-results/audit-step-editor-${theme}.png` })

    await activate(page.getByRole('button', { name: 'Automate' }))
    const schedule = page.getByRole('radio', { name: /^On a schedule/ })
    await schedule.press('Space')
    await expect(schedule).toBeChecked()
    await expect(page.getByRole('combobox', { name: 'Schedule' })).toBeVisible()
    await expect(page.getByRole('textbox', { name: 'Files to pick up' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Save schedule' })).toBeDisabled()
    await page.screenshot({ path: `test-results/audit-automate-${theme}.png` })
    const preview = page.getByRole('region', { name: 'Step preview' })
    expect((await preview.boundingBox())!.width).toBeGreaterThan(220)
    const previewTotal = preview.getByText('Total rows', { exact: true })
    await previewTotal.scrollIntoViewIfNeeded()
    await expect(previewTotal).toBeInViewport()
  })
}

test('removed step is restored by Undo', async ({ page, backend }) => {
  void backend
  await openOrders(page)
  const step = page.getByRole('button', { name: /^1 Trim whitespace/ })
  await activate(step)
  await activate(page.getByRole('button', { name: 'Remove step', exact: true }))
  await activate(page.getByRole('button', { name: 'Remove', exact: true }))
  await expect(step).toHaveCount(0)
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await activate(page.getByRole('button', { name: 'Undo', exact: true }))
  await expect(step).toBeVisible()
})
