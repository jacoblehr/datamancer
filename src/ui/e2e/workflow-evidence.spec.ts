import { mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test, type Backend } from './fixtures'

// Method: a saved trim step, then a 130-row replacement file (every code padded,
// one exact duplicate pair). Affected rows are opened from the workflow's own
// Profile at the input, after the step and on the result, and every way of
// changing what Profile shows must remove them.
const SHOT_DIR = process.env.EVIDENCE_SHOT_DIR
const WHITESPACE = /^View affected rows: 130 rows in "code"/
const DUPLICATE = /^View affected rows: 2 rows are exact duplicates/

async function setup(backend: Backend) {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const first = join(backend.dataDir, 'first.csv')
  const next = join(backend.dataDir, 'next.csv')
  await writeFile(first, 'id,code\n1, AA \n2,BB\n')
  await writeFile(next, ['id,code', ...Array.from({ length: 130 }, (_, i) => {
    const id = i === 129 ? 40 : i + 1
    return `${id}, AC-${id} `
  })].join('\n'))
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Workflow evidence' })
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath: first } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Clean codes' })
  await request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name: 'Trim code', enabled: true, config: { op: 'trim', column: 'code' } })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })
  // The chosen input is saved with the workflow; the recipe itself must not move.
  const recipe = async () => {
    const saved = await request<{ version: number; recipeSha256: string; steps: unknown }>('GET', `/workflows/${workflow.id}`)
    return JSON.stringify([saved.version, saved.recipeSha256, saved.steps])
  }
  return { next, recipe }
}

/** Stands in for the file picker, and can hold back affected-rows responses. */
async function stubNative(page: Page, openPath: string) {
  await page.addInitScript((path) => {
    const w = window as unknown as {
      __hold?: Promise<void>
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
    }
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd === 'plugin:dialog|open') return path
      const result = await invoke(cmd, args)
      if (String(args?.path).includes('affected-rows')) await w.__hold
      return result
    }
  }, openPath)
}

async function openWithNewFile(page: Page) {
  await page.goto('/')
  await page.getByText('Workflow evidence', { exact: true }).click()
  await page.getByText('Clean codes', { exact: true }).first().click()
  await page.getByRole('button', { name: 'Run on a new file…' }).click()
  await page.getByRole('dialog').getByRole('button', { name: /^Import/ }).click()
  await expect(page.getByText('next.csv is selected. Not run yet.')).toBeVisible()
  await page.getByRole('tab', { name: 'Profile' }).click()
}

async function press(page: Page, locator: ReturnType<Page['getByRole']>) {
  await locator.focus()
  await page.keyboard.press('Enter')
}

async function shots(page: Page, name: string) {
  if (!SHOT_DIR) return
  mkdirSync(SHOT_DIR, { recursive: true })
  await page.addStyleTag({ content: '*, *::before, *::after { transition: none !important; }' })
  for (const width of [800, 1024, 1440]) {
    for (const theme of ['dark', 'light']) {
      await page.setViewportSize({ width, height: 900 })
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      await page.screenshot({ path: join(SHOT_DIR, `${name}-${width}-${theme}.png`) })
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.evaluate(() => { delete document.documentElement.dataset.theme })
}

test('a saved workflow shows affected rows for the snapshot Profile is showing', async ({ page, backend }) => {
  const { next, recipe } = await setup(backend)
  const before = await recipe()
  await stubNative(page, next)
  await openWithNewFile(page)

  const whitespace = page.getByRole('button', { name: WHITESPACE })
  const heading = page.getByRole('heading', { name: /^Affected rows:/ })
  const back = page.getByRole('button', { name: 'Back to profile' })
  const input = page.getByRole('button', { name: 'Input', exact: true })
  const result = page.getByRole('button', { name: 'Result', exact: true })

  // The replacement file, past row 100, keyboard only.
  await press(page, whitespace)
  await expect(heading).toBeFocused()
  await expect(page.getByText('130 rows · Input: next.csv')).toBeVisible()
  await shots(page, '1-input-rows')
  await press(page, page.getByRole('button', { name: 'Next page' }))
  await expect(page.getByText('Rows 101–130 of 130')).toBeVisible()
  await press(page, back)
  await expect(whitespace).toBeFocused()

  // The result is a preview of the steps: trimmed, so only the duplicates remain.
  await result.click()
  await expect(whitespace).toHaveCount(0)
  await press(page, page.getByRole('button', { name: DUPLICATE }))
  await expect(page.getByText('2 rows · Preview of all steps · next.csv')).toBeVisible()
  await expect(page.getByRole('cell', { name: 'AC-40', exact: true })).toHaveCount(2)
  await shots(page, '2-result-rows')

  // Changing the cursor closes the rows, quietly, and going back does not reopen them.
  await input.click()
  await expect(heading).toHaveCount(0)
  await expect(page.getByText('The data changed.')).toHaveCount(0)

  // So does leaving Profile.
  await press(page, whitespace)
  await page.getByRole('tab', { name: 'Data' }).click()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(whitespace).toBeVisible()
  await expect(heading).toHaveCount(0)

  // And changing the input.
  await press(page, whitespace)
  const select = page.getByRole('combobox').first()
  const replacement = await select.inputValue()
  const other = await select.locator('option').evaluateAll((options, current) =>
    (options as HTMLOptionElement[]).map((option) => option.value).find((value) => value && value !== current)!, replacement)
  await select.selectOption(other)
  await expect(heading).toHaveCount(0)
  await select.selectOption(replacement)

  // After a step, reached through the step list.
  await page.getByRole('button', { name: /Trim code/ }).first().click()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await press(page, page.getByRole('button', { name: DUPLICATE }))
  await expect(page.getByText('2 rows · After step 1: Trim code · next.csv')).toBeVisible()
  await shots(page, '3-after-step-rows')

  await input.click()
  await expect(heading).toHaveCount(0)

  // A response that arrives after the rows closed never shows.
  await page.evaluate(() => {
    const w = window as unknown as { __hold: Promise<void>; __release: () => void }
    w.__hold = new Promise((resolve) => { w.__release = resolve })
  })
  await press(page, whitespace)
  await expect(page.getByText('Loading affected rows…')).toBeVisible()
  await result.click()
  await page.evaluate(() => { (window as unknown as { __release: () => void }).__release() })
  await expect(page.getByRole('button', { name: DUPLICATE })).toBeVisible()
  await expect(heading).toHaveCount(0)
  await expect(page.getByRole('cell', { name: /AC-/ })).toHaveCount(0)

  expect(await recipe()).toBe(before)

  // Back to the step, to close the rows by changing the steps themselves.
  await page.getByRole('button', { name: /Trim code/ }).first().click()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await press(page, page.getByRole('button', { name: DUPLICATE }))
  // A change made while focus is still in the rows says why they closed. The
  // step is removed by script, which leaves focus where it was.
  await expect(heading).toBeFocused()
  const script = (name: string) => page.getByRole('button', { name, exact: true }).first().evaluate((button: HTMLElement) => button.click())
  await script('Remove step')
  await script('Remove')
  await expect(heading).toHaveCount(0)
  await expect(page.getByText('The data changed. Open the rows again from Profile.')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Profile', exact: true })).toBeFocused()
  await shots(page, '4-changed-notice')
})
