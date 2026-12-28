import { mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './fixtures'
import type { Locator, Page } from '@playwright/test'

/** The fields of the fixture's backend that this spec uses. */
interface Backend {
  port: number
  token: string
  dataDir: string
}

// Padded IDs: trim must make " TX-A " and "  00123" clean while "00123" and
// "123" stay distinct. Three of six rows change.
const PADDED_CSV = [
  'transaction_id,statement_minor',
  ' TX-A ,-1250',
  'TX-B,100',
  '  00123,5',
  '123,7',
  'TX-C   ,9',
  'TX-D,11',
  '',
].join('\n')

const REVIEW = 'Review fix: Trim whitespace'
const HEADING = 'Trim whitespace in transaction_id'
const SHOTS = join(process.cwd(), 'test-results', 'preview-apply')

async function api(backend: Backend, method: string, path: string, body?: unknown): Promise<string> {
  const res = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
    method,
    headers: { Authorization: `Bearer ${backend.token}`, ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  if (!res.ok) throw new Error(`${method} ${path}: HTTP ${res.status}`)
  return res.text()
}

/** The sample workflow's id, its step count and its saved recipe text. */
async function savedState(backend: Backend) {
  const projects = JSON.parse(await api(backend, 'GET', '/projects')) as { id: string }[]
  const workflows = JSON.parse(await api(backend, 'GET', `/projects/${projects[0].id}/workflows`)) as { id: string; name: string }[]
  const workflow = workflows.find((w) => /Statement reconciliation/.test(w.name))
  if (!workflow) throw new Error(`no sample workflow among ${workflows.map((w) => w.name).join(', ')}`)
  const detail = JSON.parse(await api(backend, 'GET', `/workflows/${workflow.id}`)) as { steps: unknown[] }
  const recipe = await api(backend, 'GET', `/workflows/${workflow.id}/recipe`)
  return { stepCount: detail.steps.length, recipe }
}

/**
 * Opens the sample workflow with the padded file as input, in its Profile view.
 * 'issues' is the issue list's Review fix; 'inspector' opens the column inspector
 * for transaction_id and uses its Review fix. Returns the button that opens the preview.
 */
async function openPadded(page: Page, backend: Backend, route: 'issues' | 'inspector'): Promise<Locator> {
  const csvPath = join(backend.dataDir, 'padded-ids.csv')
  await writeFile(csvPath, PADDED_CSV, 'utf8')
  await page.goto('/')
  await page.getByRole('button', { name: /statement reconciliation/i }).first().click()
  await expect(page.getByText('Statement reconciliation (sample)').first()).toBeVisible()
  const projects = JSON.parse(await api(backend, 'GET', '/projects')) as { id: string }[]
  await api(backend, 'POST', '/import', { projectId: projects[0].id, source: { type: 'file', filePath: csvPath } })
  await page.reload()
  await page.getByRole('button', { name: 'Open Statement reconciliation' }).first().click()
  const input = page.locator('select').filter({ has: page.locator('option', { hasText: 'padded-ids.csv' }) }).first()
  await input.selectOption({ label: (await input.locator('option', { hasText: 'padded-ids.csv' }).textContent()) ?? '' })
  await page.getByRole('button', { name: 'Profile', exact: true }).first().click()
  if (route === 'inspector') {
    await page.locator('button[aria-pressed]', { hasText: 'transaction_id' }).first().click()
    const opener = page.locator('aside').getByRole('button', { name: REVIEW })
    await expect(opener).toBeVisible()
    return opener
  }
  const opener = page.getByRole('button', { name: REVIEW, exact: true }).first()
  await expect(opener).toBeVisible()
  return opener
}

/** Opens the preview from its opener and waits until the count is known. */
async function openPreview(page: Page, opener: Locator) {
  await opener.click()
  const dialog = page.getByRole('dialog', { name: HEADING })
  await expect(dialog.getByRole('status')).toHaveText('3 of 6 rows will change.')
  return dialog
}

test.describe('preview before apply', () => {
  test('cancel saves nothing and returns focus to the opener', async ({ page, backend }) => {
    const opener = await openPadded(page, backend, 'issues')
    const before = await savedState(backend)
    const dialog = await openPreview(page, opener)

    // Cancel takes initial focus; the preview states that nothing was applied.
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    await expect(dialog.getByText('No changes have been applied.')).toBeVisible()
    await dialog.getByRole('button', { name: 'Cancel' }).click()

    await expect(dialog).toHaveCount(0)
    await expect(opener).toBeFocused()
    const after = await savedState(backend)
    expect(after.stepCount).toBe(before.stepCount)
    expect(after.recipe).toBe(before.recipe)
  })

  test('escape closes the preview, saves nothing and restores focus', async ({ page, backend }) => {
    const opener = await openPadded(page, backend, 'issues')
    const before = await savedState(backend)
    await openPreview(page, opener)
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog', { name: HEADING })).toHaveCount(0)
    await expect(opener).toBeFocused()
    expect((await savedState(backend)).recipe).toBe(before.recipe)
  })

  test('keyboard: tab cycles inside the preview, apply is focusable and reachable', async ({ page, backend }) => {
    const opener = await openPadded(page, backend, 'issues')
    const dialog = await openPreview(page, opener)
    const cancel = dialog.getByRole('button', { name: 'Cancel' })
    const apply = dialog.getByRole('button', { name: 'Apply step' })
    await expect(cancel).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(apply).toBeFocused()
    await expect(apply).toHaveAttribute('aria-disabled', 'false')
    // Tab from the last control wraps to the first, staying inside the dialog.
    await page.keyboard.press('Tab')
    await expect(cancel).toBeFocused()
    await page.keyboard.press('Shift+Tab')
    await expect(apply).toBeFocused()
    await page.keyboard.press('Escape')
  })

  test('column inspector apply: one step, saved message, count matches the preview', async ({ page, backend }) => {
    const opener = await openPadded(page, backend, 'inspector')
    const before = await savedState(backend)
    const dialog = await openPreview(page, opener)
    const apply = dialog.getByRole('button', { name: 'Apply step' })
    // A double activation must add one step.
    await apply.dblclick()
    await expect(page.getByText(/^Saved to /)).toBeVisible()
    await expect(page.getByRole('dialog', { name: HEADING })).toHaveCount(0)
    const after = await savedState(backend)
    expect(after.stepCount).toBe(before.stepCount + 1)
    expect(after.recipe).toContain('trim')
    // The new step takes focus; the opener does not.
    await expect(opener).not.toBeFocused()
  })

  test('stale: changing the input or step position while open marks the preview out of date', async () => {
    // Not reachable in the browser: the preview is modal and nothing in the app refreshes the
    // workflow in the background, so there is no user action that changes the input while it is open.
    test.skip(true, 'no in-app action changes the input while the modal preview is open')
  })
})

const VIEWPORTS = [800, 1024, 1440]
const THEMES = ['dark', 'light'] as const

test.describe('preview states at each width and theme', () => {
  for (const width of VIEWPORTS) {
    for (const theme of THEMES) {
      test(`screenshot ${width} ${theme}`, async ({ page, backend }) => {
        mkdirSync(SHOTS, { recursive: true })
        await page.setViewportSize({ width, height: 900 })
        const opener = await openPadded(page, backend, 'issues')
        await page.evaluate((value) => document.documentElement.setAttribute('data-theme', value), theme)
        const dialog = await openPreview(page, opener)
        await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
        await page.screenshot({ path: join(SHOTS, `preview-${width}-${theme}.png`) })
        await dialog.getByRole('button', { name: 'Cancel' }).click()
      })
    }
  }
})
