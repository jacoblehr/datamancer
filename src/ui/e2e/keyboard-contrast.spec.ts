import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { contrast } from './contrast'
import { expect, test, type Backend } from './fixtures'

// Method: a small export with padded ids and blank emails, a workflow built in
// the UI, and a width at which the Runs panel floats over the data grid.
const COLUMNS = ['id', 'email', 'region', 'plan', 'owner', 'status']

async function setup(backend: Backend) {
  async function request<T>(method: string, path: string, body: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
      method, headers: { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }, body: JSON.stringify(body),
    })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Keyboard' })
  const rows = Array.from({ length: 20 }, (_, i) => [` C${i} `, i < 8 ? '' : `user${i}@example.com`, 'north', 'basic', 'sam', 'open'].join(','))
  const filePath = join(backend.dataDir, 'customers.csv')
  await writeFile(filePath, [COLUMNS.join(','), ...rows].join('\n'))
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Rules' })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })
}

async function press(target: Locator) {
  await target.focus()
  await target.press('Enter')
}

async function open(page: Page, backend: Backend, theme: 'light' | 'dark') {
  await setup(backend)
  await page.setViewportSize({ width: 1024, height: 800 })
  await page.addInitScript((theme) => localStorage.setItem('datamancer-theme', theme), theme)
  await page.goto('/')
  await page.getByText('Keyboard', { exact: true }).click()
  await page.getByText('Rules', { exact: true }).first().click()
  await expect(page.getByText(/^Rows 1-\d+ of 20/)).toBeVisible()
}

async function addRule(page: Page, check: 'nonblank' | 'unique', column: string) {
  await press(page.getByRole('button', { name: 'Add step', exact: true }).first())
  const draft = page.getByRole('region', { name: 'New step draft' })
  await press(draft.getByRole('button', { name: 'Checks', exact: true }))
  await draft.locator('select').first().selectOption(check)
  if (check === 'nonblank') await draft.locator('select').nth(1).selectOption(column)
  else await draft.getByRole('checkbox', { name: new RegExp(`${column}$`) }).check()
  // The button does nothing until the preview has an answer.
  await expect(draft.getByText(/This rule fails on \d+ rows now|All rows pass this rule now/)).toBeVisible()
  await press(draft.getByRole('button', { name: 'Add rule' }))
  await expect(draft).toBeHidden()
}

for (const theme of ['light', 'dark'] as const) {
  test(`preparation flow keyboard and contrast (${theme})`, async ({ page, backend }, info) => {
    async function measure(label: string, locator: Locator) {
      await expect(locator).toBeVisible()
      await page.mouse.move(0, 0)
      const ratio = await contrast(locator)
      console.log(`${theme}: ${label} ${ratio.toFixed(2)}:1`)
      expect.soft(ratio, label).toBeGreaterThanOrEqual(4.5)
    }
    const shot = (name: string) => page.screenshot({ path: info.outputPath(`${name}-${theme}.png`), animations: 'disabled' })
    await open(page, backend, theme)

    // Profile: warning badges, then a modal that must keep Shift+Tab inside.
    await press(page.getByRole('tab', { name: 'Profile' }))
    await measure('Issues count badge', page.locator('.warning-on-tint').first())
    await measure('Column card badge', page.locator('.badge-warning').first())
    await shot('badges')
    await press(page.getByRole('button', { name: 'Review fix: Trim whitespace' }).first())
    const dialog = page.getByRole('dialog')
    const controls = dialog.locator('button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"]):not([data-focus-skip])')
    await expect(dialog.getByRole('button', { name: /^Apply/ })).toBeEnabled()
    // WebKitGTK sends this for Shift+Tab. Chromium never does, so send it by hand.
    await controls.first().focus()
    await controls.first().dispatchEvent('keydown', { key: 'Unidentified', code: 'Tab', shiftKey: true, bubbles: true })
    await expect(controls.last()).toBeFocused()
    await dialog.focus()
    await page.keyboard.press('Shift+Tab')
    await expect(controls.last()).toBeFocused()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()

    await press(page.getByRole('tab', { name: 'Data' }))
    await addRule(page, 'nonblank', 'email')
    await addRule(page, 'unique', 'id')
    await press(page.getByRole('button', { name: 'Run', exact: true }))
    const runs = page.getByRole('button', { name: 'Runs', exact: true })
    const close = page.getByRole('button', { name: 'Close Runs' })
    if (!await close.isVisible()) await press(runs)
    await measure('Failed run error', page.locator('.error-on-tint > span > span').first())
    await shot('failed-run')

    // Tab still reaches the panel: it comes before the covered controls in tab order.
    await runs.focus()
    const affected = page.getByRole('button', { name: 'View affected rows' })
    await expect(async () => {
      await page.keyboard.press('Tab')
      await expect(affected).toBeFocused({ timeout: 100 })
    }).toPass({ intervals: [50] })
    await expect(close).toBeVisible()

    // A control clear of the floating panel leaves it open; one behind it closes it.
    await page.getByRole('button', { name: 'Sort by id' }).focus()
    await page.waitForTimeout(100)
    await expect(close).toBeVisible()
    const hidden = page.getByRole('button', { name: 'Sort by status' })
    await hidden.focus()
    await expect(close).toBeHidden()
    await expect(hidden).toBeFocused()

    // Removing a step keeps focus on the steps.
    const rows = page.locator('[data-step-row]')
    const confirm = page.locator('.step-remove-confirm')
    await press(rows.nth(1))
    const trash = page.getByRole('button', { name: 'Remove step' })
    await press(trash)
    await press(page.getByRole('button', { name: 'Cancel', exact: true }))
    await expect(trash).toBeFocused()
    await press(trash)
    await measure('Remove confirm button', confirm)
    await shot('remove-confirm')
    await press(confirm)
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toBeFocused()
    await press(rows.first())
    await press(trash)
    await press(confirm)
    await expect(rows).toHaveCount(0)
    await expect(page.locator('[data-add-step]')).toBeFocused()
  })
}

for (const width of [800, 1024]) {
  test(`arrow keys never leave the selected cell behind the Runs panel (${width}px)`, async ({ page, backend }) => {
    await open(page, backend, 'dark')
    await page.setViewportSize({ width, height: 800 })
    await press(page.getByRole('button', { name: 'Runs', exact: true }))
    const close = page.getByRole('button', { name: 'Close Runs' })
    await expect(close).toBeVisible()
    const grid = page.getByRole('region', { name: /^Data table/ })
    await grid.focus()
    // The first cell is clear of the panel, so selecting it leaves the panel open.
    await grid.press('ArrowRight')
    await expect(page.locator('[data-cell-id$="::id"]').first()).toHaveClass(/ring-brand/)
    await page.waitForTimeout(100)
    await expect(close).toBeVisible()
    for (const column of COLUMNS.slice(1)) {
      await grid.press('ArrowRight')
      await expect(page.locator(`[data-cell-id$="::${column}"]`).first()).toHaveClass(/ring-brand/)
    }
    await expect(close).toBeHidden()
    await expect(grid).toBeFocused()
    const onTop = await page.locator('[data-cell-id$="::status"]').first().evaluate((cell) => {
      const box = cell.getBoundingClientRect()
      return cell.contains(document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2))
    })
    expect(onTop).toBe(true)
  })
}

test('closing the Runs panel returns focus to the Runs button', async ({ page, backend }) => {
  await open(page, backend, 'dark')
  const runs = page.getByRole('button', { name: 'Runs', exact: true })
  for (const width of [800, 1024, 1440]) {
    await page.setViewportSize({ width, height: 800 })
    await press(runs)
    await press(page.getByRole('button', { name: 'Close Runs' }))
    await expect(page.getByRole('button', { name: 'Close Runs' })).toBeHidden()
    await expect(runs).toBeFocused()
  }
})

for (const width of [800, 1024]) {
  for (const key of ['Home', 'PageUp']) {
    test(`${key} does not leave a hidden selected cell behind the Runs panel (${width}px)`, async ({ page, backend }) => {
      await open(page, backend, 'dark')
      await page.setViewportSize({ width, height: 800 })
      const grid = page.getByRole('region', { name: /^Data table/ })
      await grid.focus()
      for (const column of COLUMNS) {
        await grid.press('ArrowRight')
        await expect(page.locator(`[data-cell-id$="::${column}"][data-selected]`)).toBeVisible()
      }
      // Opening the panel and clicking a row number moves no selection, so the cell starts hidden.
      await page.getByRole('button', { name: 'Runs', exact: true }).click()
      const close = page.getByRole('button', { name: 'Close Runs' })
      await expect(close).toBeVisible()
      await grid.locator('tbody tr td:first-child').first().click()
      await expect(grid).toBeFocused()
      await expect(close).toBeVisible()
      await grid.press(key)
      await expect(close).toBeHidden()
      await expect(grid).toBeFocused()
    })
  }
}
