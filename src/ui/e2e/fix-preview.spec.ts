import { mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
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
const duplicates = resolve(dirname(fileURLToPath(import.meta.url)), '../../../examples/sample-reconciliation/statement-duplicate.csv')
const SHOTS = join(process.cwd(), 'test-results', 'preview-apply')

async function api<T = unknown>(backend: Backend, method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
    method,
    headers: { Authorization: `Bearer ${backend.token}`, ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  if (!res.ok) throw new Error(`${method} ${path}: HTTP ${res.status} ${await res.text()}`)
  const text = await res.text()
  // The recipe export is YAML; everything else is JSON.
  return (text.startsWith('{') || text.startsWith('[') ? JSON.parse(text) : text) as T
}

interface Saved { id: string; name: string; steps: { id: string; name: string; config: Record<string, unknown> }[] }

async function workflows(backend: Backend): Promise<Saved[]> {
  const projects = await api<{ id: string }[]>(backend, 'GET', '/projects')
  return api<Saved[]>(backend, 'GET', `/projects/${projects[0].id}/workflows`)
}

/** Every workflow's saved recipe text, for "nothing was saved". */
async function savedRecipes(backend: Backend): Promise<string> {
  const all = await workflows(backend)
  return (await Promise.all(all.map(async (w) => JSON.stringify(await api(backend, 'GET', `/workflows/${w.id}/recipe`))))).join('\n')
}

async function sample(backend: Backend): Promise<Saved> {
  const found = (await workflows(backend)).find((w) => /Statement reconciliation/.test(w.name))
  if (!found) throw new Error('no sample workflow')
  return api<Saved>(backend, 'GET', `/workflows/${found.id}`)
}

/** Opens the sample project and imports `file` into it, as the desktop's file dialog would. */
async function openSampleWith(page: Page, backend: Backend, file: string) {
  await page.goto('/')
  await page.getByRole('button', { name: /statement reconciliation/i }).first().click()
  await expect(page.getByText('Statement reconciliation (sample)').first()).toBeVisible()
  const projects = await api<{ id: string }[]>(backend, 'GET', '/projects')
  await api(backend, 'POST', '/import', { projectId: projects[0].id, source: { type: 'file', filePath: file } })
  await page.reload()
  await page.getByRole('button', { name: 'Open Statement reconciliation' }).first().click()
}

async function selectInput(page: Page, name: string) {
  const input = page.locator('select').filter({ has: page.locator('option', { hasText: name }) }).first()
  await input.selectOption({ label: (await input.locator('option', { hasText: name }).textContent()) ?? '' })
}

async function paddedFile(backend: Backend): Promise<string> {
  const path = join(backend.dataDir, 'padded-ids.csv')
  await writeFile(path, PADDED_CSV, 'utf8')
  return path
}

/**
 * The Profile view of the padded file, in the sample workflow or on the dataset
 * alone. Returns the issue list's button or the column inspector's.
 */
async function openPadded(page: Page, backend: Backend, route: 'issues' | 'inspector', where: 'workflow' | 'dataset' = 'workflow'): Promise<Locator> {
  await openSampleWith(page, backend, await paddedFile(backend))
  if (where === 'workflow') await selectInput(page, 'padded-ids.csv')
  else await page.getByRole('button', { name: /^padded-ids\.csv/ }).first().click()
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  let opener = page.getByRole('button', { name: REVIEW, exact: true }).first()
  if (route === 'inspector') {
    await page.locator('button[aria-pressed]', { hasText: 'transaction_id' }).first().click()
    opener = page.locator('aside').getByRole('button', { name: REVIEW })
  }
  await expect(opener).toBeVisible()
  return opener
}

async function openPreview(page: Page, opener: Locator) {
  await opener.click()
  const dialog = page.getByRole('dialog', { name: HEADING })
  await expect(dialog.getByRole('status')).toHaveText('3 of 6 rows will change.')
  return dialog
}

/** Makes step creation fail in the app, to reach the apply-failure state. */
async function failStepCreation(page: Page) {
  await page.evaluate(() => {
    // SAFETY: the e2e shim's backend function, an untyped global.
    const w = window as unknown as { __datamancerBackend: (...args: unknown[]) => Promise<unknown> }
    const real = w.__datamancerBackend
    w.__datamancerBackend = (...args) => args[0] === 'POST' && String(args[1]).endsWith('/steps')
      ? Promise.resolve({ ok: false, value: { status: 500, message: 'forced failure' } })
      : real(...args)
  })
}

/** Exactly one step row has focus, and it is the selected one. */
async function expectNewStepFocused(page: Page) {
  await expect(page.locator('[data-step-row]:focus')).toHaveCount(1)
  await expect(page.locator('[data-step-row]:focus')).toContainText(/trim|Remove duplicates/i)
}

for (const route of ['issues', 'inspector'] as const) {
  test.describe(`preview before apply: ${route}`, () => {
    test('Cancel and Escape save nothing and return focus to the opener', async ({ page, backend }) => {
      const opener = await openPadded(page, backend, route)
      const before = await savedRecipes(backend)
      for (const close of ['cancel', 'escape'] as const) {
        const dialog = await openPreview(page, opener)
        await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
        await expect(dialog.getByText('No changes have been applied.')).toBeVisible()
        if (close === 'cancel') await page.keyboard.press('Enter')
        else await page.keyboard.press('Escape')
        await expect(dialog).toHaveCount(0)
        await expect(opener).toBeFocused()
      }
      expect(await savedRecipes(backend)).toBe(before)
    })

    test('double activation adds one step and focuses it', async ({ page, backend }) => {
      const opener = await openPadded(page, backend, route)
      const before = await sample(backend)
      const dialog = await openPreview(page, opener)
      await dialog.getByRole('button', { name: 'Apply step' }).dblclick()
      await expect(page.getByText('Saved to Statement reconciliation (sample)')).toBeVisible()
      await expect(dialog).toHaveCount(0)
      await expectNewStepFocused(page)
      expect((await sample(backend)).steps).toHaveLength(before.steps.length + 1)
    })
  })
}

test('keyboard: Tab stays inside the preview and Enter applies once', async ({ page, backend }) => {
  const opener = await openPadded(page, backend, 'issues')
  const before = await sample(backend)
  await opener.focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: HEADING })
  await expect(dialog.getByRole('status')).toHaveText('3 of 6 rows will change.')
  const cancel = dialog.getByRole('button', { name: 'Cancel' })
  const apply = dialog.getByRole('button', { name: 'Apply step' })
  await expect(cancel).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(apply).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(cancel).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await expect(apply).toBeFocused()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expectNewStepFocused(page)
  expect((await sample(backend)).steps).toHaveLength(before.steps.length + 1)
})

test('workflow shortcuts do nothing while the preview is open', async ({ page, backend }) => {
  const opener = await openPadded(page, backend, 'issues')
  const { id } = await sample(backend)
  const runs = async () => (await api<unknown[]>(backend, 'GET', `/workflows/${id}/runs?limit=10`)).length
  const dialog = await openPreview(page, opener)
  const profileTab = page.getByRole('tab', { name: 'Profile', exact: true })

  await page.keyboard.press('Control+Enter')
  await page.keyboard.press('Control+1')
  // The palette, which can also run the workflow, does not open over the preview.
  const palette = page.getByRole('dialog', { name: 'Command palette' })
  await page.keyboard.press('Control+k')
  await page.keyboard.press('Control+p')
  await expect(palette).toHaveCount(0)
  await expect(dialog).toBeVisible()
  await expect(profileTab).toHaveAttribute('aria-selected', 'true')

  // Once it is closed both work, and the run they start is the only one.
  await page.keyboard.press('Escape')
  await page.keyboard.press('Control+Enter')
  await expect.poll(runs).toBe(1)
  await page.keyboard.press('Control+1')
  await expect(profileTab).toHaveAttribute('aria-selected', 'false')
  await page.keyboard.press('Control+k')
  await expect(palette).toBeVisible()
})

test('removing duplicate rows says how many go and shows them', async ({ page, backend }) => {
  const file = join(backend.dataDir, 'repeated.csv')
  await writeFile(file, 'id,amount\nA,1\nB,2\nC,3\nD,4\nE,5\nB,2\nD,4\n', 'utf8')
  await openSampleWith(page, backend, file)
  await selectInput(page, 'repeated.csv')
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  await page.getByRole('button', { name: 'Review fix: Remove exact duplicate rows' }).click()
  const dialog = page.getByRole('dialog', { name: 'Remove exact duplicate rows' })
  await expect(dialog.getByRole('status')).toHaveText('2 of 7 rows will be removed.')
  const table = dialog.getByRole('table', { name: 'Sample of the rows that will be removed:' })
  await expect(table.getByRole('row')).toHaveCount(3)
  await expect(table.getByRole('cell', { name: 'B', exact: true })).toBeVisible()
  await expect(table.getByRole('cell', { name: 'D', exact: true })).toBeVisible()
  await expect(dialog.getByText(/None of the first/)).toHaveCount(0)
  mkdirSync(SHOTS, { recursive: true })
  await page.screenshot({ path: join(SHOTS, 'preview-dedup.png') })

  // The backend leaves the sample out when it cannot compute one: counts and Apply stay.
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.evaluate(() => {
    // SAFETY: the e2e shim's backend function, an untyped global.
    const w = window as unknown as { __datamancerBackend: (...args: unknown[]) => Promise<{ ok: boolean; value: { removed?: unknown } }> }
    const real = w.__datamancerBackend
    w.__datamancerBackend = async (...args) => {
      const result = await real(...args)
      if (args[1] === '/transform/preview') delete result.value.removed
      return result
    }
  })
  await page.getByRole('button', { name: 'Review fix: Remove exact duplicate rows' }).click()
  await expect(dialog.getByRole('status')).toHaveText('2 of 7 rows will be removed.')
  await expect(dialog.getByText('A sample of the removed rows isn’t available for this data.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Apply step' })).toHaveAttribute('aria-disabled', 'false')
})

test('dataset view: a failed apply leaves no workflow, a double apply makes one', async ({ page, backend }) => {
  const opener = await openPadded(page, backend, 'issues', 'dataset')
  const before = await workflows(backend)
  const dialog = await openPreview(page, opener)
  const apply = dialog.getByRole('button', { name: 'Apply and create workflow' })

  await failStepCreation(page)
  await apply.click()
  await expect(dialog.getByRole('alert')).toHaveText('Couldn’t apply the step. Nothing was changed.')
  expect(await workflows(backend)).toHaveLength(before.length)

  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await page.reload()
  await page.getByRole('button', { name: 'Open Statement reconciliation' }).first().click()
  await page.getByRole('button', { name: /^padded-ids\.csv/ }).first().click()
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  await openPreview(page, page.getByRole('button', { name: REVIEW, exact: true }).first())
  await apply.dblclick()
  await expect(page.getByText('Saved to Clean padded-ids.csv')).toBeVisible()
  await expectNewStepFocused(page)
  const after = await workflows(backend)
  expect(after).toHaveLength(before.length + 1)
  expect((await api<Saved>(backend, 'GET', `/workflows/${after.find((w) => w.name === 'Clean padded-ids.csv')!.id}`)).steps).toHaveLength(1)
})

test('run history: preview, stale after a step changes, then apply once', async ({ page, backend }) => {
  await openSampleWith(page, backend, duplicates)
  await selectInput(page, 'statement-duplicate.csv')
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await page.getByRole('button', { name: 'Runs' }).click()
  await expect(page.getByText(/ rows? fails?$/).first()).toBeVisible()
  await page.getByRole('button', { name: 'Suggest a fix' }).first().click()
  const opener = page.getByLabel('Suggested fixes').getByRole('button', { name: 'Add this step before the failed step' })
  const before = await sample(backend)
  const recipes = await savedRecipes(backend)

  await opener.click()
  const dialog = page.getByRole('dialog', { name: 'Remove duplicates before the check' })
  await expect(dialog.getByRole('status')).toHaveText(/rows will be removed\./)
  await expect(dialog.getByText(/^Applies after step 2: /)).toBeVisible()
  await dialog.getByRole('button', { name: 'Cancel' }).click()
  await expect(opener).toBeFocused()
  expect(await savedRecipes(backend)).toBe(recipes)

  await opener.click()
  await expect(dialog.getByRole('status')).toHaveText(/rows will be removed\./)
  // The step before the position is renamed elsewhere. The modal blocks every in-app way to
  // reload the workflow, so the Run button behind it is clicked from script to stand in for one.
  await api(backend, 'PUT', `/workflows/${before.id}/steps/${before.steps[1].id}`, { ...before.steps[1], name: 'Renamed elsewhere' })
  await page.getByRole('button', { name: 'Run', exact: true }).evaluate((button: HTMLElement) => button.click())
  await expect(dialog.getByRole('status')).toHaveText('The data changed. Preview again.')
  const apply = dialog.getByRole('button', { name: 'Apply step' })
  await expect(apply).toHaveAttribute('aria-disabled', 'true')
  await apply.click({ force: true })
  expect((await sample(backend)).steps).toHaveLength(before.steps.length)

  await dialog.getByRole('button', { name: 'Preview again' }).click()
  await expect(dialog.getByRole('status')).toHaveText(/rows will be removed\./)
  await expect(dialog.getByText('Applies after step 2: Renamed elsewhere.')).toBeVisible()
  await apply.dblclick()
  await expect(page.getByText(/^Saved to Statement reconciliation \(sample\)/)).toBeVisible()
  await expectNewStepFocused(page)
  expect((await sample(backend)).steps).toHaveLength(before.steps.length + 1)
})

for (const width of [800, 1024, 1440]) {
  for (const theme of ['dark', 'light'] as const) {
    test(`screenshot ${width} ${theme}`, async ({ page, backend }) => {
      mkdirSync(SHOTS, { recursive: true })
      await page.addInitScript((value) => localStorage.setItem('datamancer-theme', value), theme)
      // Set up at full width, then narrow with the preview open.
      const dialog = await openPreview(page, await openPadded(page, backend, 'issues'))
      await page.setViewportSize({ width, height: 900 })
      await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
      await expect(dialog.getByRole('button', { name: 'Apply step' })).toBeInViewport()
      await page.screenshot({ path: join(SHOTS, `preview-${width}-${theme}.png`) })
    })
  }
}
