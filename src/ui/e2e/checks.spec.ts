import { mkdirSync, readdirSync, rmSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Method: 240 rows where 130 emails are blank (null, empty, spaces) and every
// id has a twin that differs only by surrounding spaces. Both rules are added
// in the built UI while they fail, then the workflow is run and the rejected
// rows are opened. Focus is asserted after each step.
const SHOT_DIR = process.env.CHECKS_SHOT_DIR

async function shot(page: Page, name: string) {
  if (!SHOT_DIR) return
  mkdirSync(SHOT_DIR, { recursive: true })
  await page.screenshot({ path: join(SHOT_DIR, `${name}.png`) })
}

async function setup(backend: { port: number; token: string; dataDir: string }) {
  const base = `http://127.0.0.1:${backend.port}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body: unknown): Promise<T> {
    const response = await fetch(`${base}${path}`, { method, headers, body: JSON.stringify(body) })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Rule checks' })
  const rows = Array.from({ length: 240 }, (_, i) => {
    const id = i < 120 ? `C${i}` : ` C${i - 120} `
    const email = i < 130 ? ['', '   ', ''][i % 3] : `user${i}@example.com`
    return `"${id}","${email}"`
  })
  const filePath = join(backend.dataDir, 'customers.csv')
  await writeFile(filePath, ['id,email', ...rows].join('\n'))
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Customer rules' })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })
}

const draft = (page: Page) => page.getByRole('region', { name: 'New step draft' })
const addStep = (page: Page) => page.getByRole('button', { name: 'Add step', exact: true }).first()
const stepRow = (page: Page, name: RegExp) => page.locator('[data-step-row]').filter({ hasText: name })

async function press(page: Page, target: Locator) {
  await target.focus()
  await page.keyboard.press('Enter')
}

test('rules are added while failing, and their rows are read with focus kept', async ({ page, backend }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  await setup(backend)
  await page.goto('/')
  await page.getByText('Rule checks', { exact: true }).click()
  await page.getByText('Customer rules', { exact: true }).first().click()

  // An empty workflow: the draft opens, and closing it returns focus.
  await press(page, addStep(page))
  await expect(draft(page)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(draft(page)).toBeHidden()
  await expect(addStep(page)).toBeFocused()

  async function chooseCheck(check: string) {
    await press(page, addStep(page))
    await press(page, draft(page).getByRole('button', { name: 'Checks', exact: true }))
    await draft(page).locator('select').first().selectOption(check)
  }

  await chooseCheck('nonblank')
  await expect(draft(page).getByText('Choose what the rule checks.')).toBeVisible()
  await expect(draft(page).getByRole('button', { name: 'Cancel' })).toBeVisible()
  await draft(page).locator('select').nth(1).selectOption('email')
  await expect(draft(page).getByText('This rule fails on 130 rows now. You can still add it.')).toBeVisible()
  await expect(draft(page).getByText('No rows would be changed')).toHaveCount(0)
  await shot(page, '1-draft-failing')
  await press(page, draft(page).getByRole('button', { name: 'Add rule' }))
  await expect(stepRow(page, /email has no blank values/)).toBeFocused()

  // The data view after a failing rule shows the data and says why.
  await expect(page.getByText(/^⚠ Rule .* fails on this data\./)).toBeVisible()
  await expect(page.getByText(/internal server error/i)).toHaveCount(0)
  await expect(page.getByText(/^Rows 1-\d+ of 240/)).toBeVisible()
  await shot(page, '2-data-through-failing-rule')

  // A second rule after the failing one.
  await chooseCheck('unique')
  await draft(page).getByRole('checkbox', { name: /id$/ }).check()
  await expect(draft(page).getByText(/This rule fails on \d+ rows now|All rows pass this rule now/)).toBeVisible()
  await press(page, draft(page).getByRole('button', { name: 'Add rule' }))
  await expect(page.locator('[data-step-row]')).toHaveCount(2)
  await expect(page.locator('[data-step-row]').nth(1)).toBeFocused()

  await press(page, page.getByRole('button', { name: 'Run', exact: true }))
  await press(page, page.getByRole('button', { name: 'Details', exact: true }))
  await expect(page.getByText('Rejected candidate. Not published.').first()).toBeVisible()
  await expect(page.getByText(/email · 130 rows fail$/).first()).toBeVisible()
  await expect(page.getByText('Later rules were not checked.').first()).toBeVisible()
  // The verdict states one count; the engine's own summary stays out of it.
  await expect(page.getByText('Rejected candidate. Not published.').first().locator('..')).not.toContainText('blank value(s)')
  await shot(page, '3-verdict')

  const opener = page.getByRole('button', { name: 'View affected rows' }).first()
  await press(page, opener)
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('heading', { level: 2, name: /^Affected rows:/ }).last()).toBeFocused()
  await expect(dialog.getByText(/130 rows · Input to .*, run /)).toBeVisible()
  await expect(dialog.getByRole('columnheader', { name: 'email' })).toBeVisible()
  await expect(dialog.getByText('Rows 1–100 of 130')).toBeVisible()
  await shot(page, '4-affected-rows')
  const next = dialog.getByRole('button', { name: 'Next page' })
  await press(page, next)
  await expect(dialog.getByText('Rows 101–130 of 130')).toBeVisible()
  await expect(next).toBeFocused()
  const previous = dialog.getByRole('button', { name: 'Previous page' })
  await press(page, previous)
  await expect(dialog.getByText('Rows 1–100 of 130')).toBeVisible()
  await expect(previous).toBeFocused()

  // The opened rows survive a layout width change.
  await page.setViewportSize({ width: 800, height: 800 })
  await expect(dialog.getByText('Rows 1–100 of 130')).toBeVisible()
  await shot(page, '5-affected-rows-800')
  await page.setViewportSize({ width: 1440, height: 900 })
  await press(page, dialog.getByRole('button', { name: 'Back to run' }))
  await expect(dialog).toBeHidden()
  await expect(opener).toBeFocused()
  await press(page, opener)
  await page.keyboard.press('Escape')
  await expect(opener).toBeFocused()

  await page.evaluate(() => { document.documentElement.dataset.theme = 'light' })
  await shot(page, '6-verdict-light')
  await press(page, page.getByRole('button', { name: 'Open the check’s input' }).first())
  // The input opens as a dataset, which takes focus on its name.
  await expect(page.getByRole('heading', { name: 'customers.csv' })).toBeFocused()
  // With the retained rows gone, the view says so and the card keeps focus.
  await page.getByRole('tab', { name: 'Customer rules' }).click()
  if (!await page.getByRole('button', { name: 'View affected rows' }).first().isVisible()) {
    await page.getByRole('button', { name: /^Runs/ }).click()
  }
  for (const file of readdirSync(join(backend.dataDir, 'datasets'))) rmSync(join(backend.dataDir, 'datasets', file), { recursive: true })
  await press(page, page.getByRole('button', { name: 'View affected rows' }).first())
  const unavailable = 'The rows for this run are no longer available. Run again.'
  await expect(page.getByRole('dialog').getByText(unavailable)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByText(unavailable)).toBeFocused()
  expect(errors).toEqual([])
})
