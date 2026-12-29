import { mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Method: one ID is only spaces, one is null, names are padded and one note is
// null. A trim then turns the spaces-only ID into empty text, which a saved
// "not null" rule passes. The preview, grid, profile, rows view and check form
// must each still say what is blank.
const SHOT_DIR = process.env.BLANK_SHOT_DIR
const CSV = 'customer_id,name,email\n00123,Ada,ada@example.test\n   ,Barbara ,barbara@example.test\n,Katherine,\n00124, Alan,   \n'

async function shot(page: Page, name: string) {
  if (!SHOT_DIR) return
  mkdirSync(SHOT_DIR, { recursive: true })
  await page.addStyleTag({ content: '* { transition: none !important }' })
  for (const theme of ['dark', 'light']) {
    await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
    await page.screenshot({ path: join(SHOT_DIR, `${name}-${theme}.png`) })
  }
  await page.evaluate(() => { document.documentElement.dataset.theme = 'dark' })
}

test('blank values are named in the preview, grid, profile and check form', async ({ page, backend }) => {
  const base = `http://127.0.0.1:${backend.port}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body: unknown): Promise<T> {
    const response = await fetch(`${base}${path}`, { method, headers, body: JSON.stringify(body) })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Blank values' })
  const filePath = join(backend.dataDir, 'customers.csv')
  await writeFile(filePath, CSV)
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Customer ids' })
  await request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name: 'Trim IDs', enabled: true, config: { op: 'trim', column: 'customer_id' } })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })

  await page.goto('/')
  await page.getByText('Blank values', { exact: true }).click()
  await page.getByRole('button', { name: /^customers\.csv / }).click()

  // Grid: spaces are marked, and null is a word.
  await expect(page.getByRole('cell').or(page.getByLabel('Cell customer_id: null')).first()).toBeVisible()
  await expect(page.locator('.whitespace-mark').first()).toBeVisible()
  await expect(page.getByLabel('Cell name: Barbara').locator('.whitespace-mark')).toHaveText('·')
  await shot(page, '1-grid-input')

  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(page.getByText('2 blank (1 empty or spaces, 1 null)').first()).toBeVisible()
  await shot(page, '2-profile-input')
  const opener = page.getByRole('button', { name: /^View affected rows: 2 blank \(1 empty or spaces, 1 null\) in "customer_id"/ })
  await opener.click()
  await expect(page.getByRole('cell', { name: 'Katherine' })).toBeVisible()
  await expect(page.getByRole('cell', { name: 'barbara@example.test' })).toBeVisible()
  await shot(page, '3-blank-rows')
  await page.getByRole('button', { name: 'Back to profile' }).click()
  await expect(opener).toBeFocused()

  // Import preview marks the same spaces.
  await page.goto('/')
  await page.evaluate((selected) => {
    type Invoke = (cmd: string, args?: unknown) => Promise<unknown>
    const shim = window as unknown as { __TAURI_INTERNALS__: { invoke: Invoke } }
    const real = shim.__TAURI_INTERNALS__.invoke
    shim.__TAURI_INTERNALS__.invoke = async (cmd, args) => cmd === 'plugin:dialog|open' ? selected : real(cmd, args)
  }, filePath)
  await page.getByText('Blank values', { exact: true }).click()
  await page.getByRole('button', { name: 'Import', exact: true }).click()
  await page.getByRole('menuitem', { name: /^Data file/ }).click()
  const preview = page.getByRole('dialog', { name: 'Preview import' })
  await expect(preview.locator('.whitespace-mark').first()).toBeVisible()
  await shot(page, '4-import-preview')
  await preview.getByRole('button', { name: 'Cancel' }).click()

  // Workflow: after the trim the ID is empty text, not null.
  await page.getByText('Customer ids', { exact: true }).first().click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByLabel('Cell customer_id: empty').first()).toBeVisible()
  await expect(page.getByLabel('Cell customer_id: null').first()).toBeVisible()
  await shot(page, '5-grid-result')
  await page.getByRole('tab', { name: 'Profile' }).or(page.getByRole('button', { name: 'Profile', exact: true })).first().click()
  await expect(page.getByText('2 blank (1 empty or spaces, 1 null)').first()).toBeVisible()
  await shot(page, '6-profile-result')

  // Inside the saved workflow the same observation opens its rows, on the result and on the input.
  const blankRows = page.getByRole('button', { name: /^View affected rows: 2 blank \(1 empty or spaces, 1 null\) in "customer_id"/ })
  const rowsHeading = page.getByRole('heading', { name: /^Affected rows: 2 blank/ })
  for (const [side, marker] of [['Result', 'empty'], ['Input', '···']] as const) {
    await page.getByRole('button', { name: side, exact: true }).or(page.getByRole('tab', { name: side, exact: true })).first().click()
    await blankRows.focus()
    await page.keyboard.press('Enter')
    await expect(rowsHeading).toBeFocused()
    await expect(page.getByRole('cell', { name: 'barbara@example.test' })).toBeVisible()
    await expect(page.getByRole('cell', { name: 'Katherine' })).toBeVisible()
    await expect(page.locator('tbody tr').filter({ hasText: 'barbara@example.test' }).locator('td').nth(1)).toContainText(marker)
    await shot(page, `6-workflow-rows-${side.toLowerCase()}`)
    await page.getByRole('button', { name: 'Back to profile' }).click()
    await expect(blankRows).toBeFocused()
  }

  // Check names say what counts, and the not-null rule says what it lets through.
  await page.getByRole('button', { name: 'Add step', exact: true }).first().click()
  const draft = page.getByRole('region', { name: 'New step draft' })
  await draft.getByRole('button', { name: 'Checks', exact: true }).click()
  const check = draft.locator('select').first()
  await expect(check.locator('option')).toContainText(['Share of values that are not null', 'Values are not blank (empty, spaces or null)'])
  await check.selectOption('not_null')
  await draft.locator('select').nth(1).selectOption('customer_id')
  await expect(draft.getByText('Empty text and spaces count as filled. To stop them, use Values are not blank.')).toBeVisible()
  await shot(page, '7-check-not-null')
})
