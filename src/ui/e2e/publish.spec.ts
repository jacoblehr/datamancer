import { mkdirSync, readFileSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test, type Backend } from './fixtures'

// Method: 150 rows with padded names, one trim step. The native save dialog is
// stood in for by a path set on the page; everything else is the built app.
const SHOT_DIR = process.env.PUBLISH_SHOT_DIR

async function shot(page: Page, name: string) {
  if (!SHOT_DIR) return
  mkdirSync(SHOT_DIR, { recursive: true })
  await page.screenshot({ path: join(SHOT_DIR, `${name}.png`) })
}

async function setup(backend: Backend) {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: JSON.stringify(body) })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Publishing' })
  const filePath = join(backend.dataDir, 'customers.csv')
  await writeFile(filePath, ['id,name', ...Array.from({ length: 150 }, (_, i) => `${i},"  name ${i}  "`)].join('\n'))
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Clean customers' })
  const step = (name: string, config: object) =>
    request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name, enabled: true, config })
  await step('Trim name', { op: 'trim', column: 'name' })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })
  return { step }
}

/** Stands in for the native save dialog: it answers with window.__savePath. */
async function stubSaveDialog(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as {
      __savePath: string | null
      __saveCalls: number
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> }
    }
    w.__savePath = null
    w.__saveCalls = 0
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd !== 'plugin:dialog|save') return invoke(cmd, args)
      w.__saveCalls += 1
      return w.__savePath
    }
  })
}

const saveAs = (page: Page, path: string | null) =>
  page.evaluate((value) => { (window as unknown as { __savePath: string | null }).__savePath = value }, path)
const saveCalls = (page: Page) => page.evaluate(() => (window as unknown as { __saveCalls: number }).__saveCalls)

test('only the current passing run is published, and the last file is kept', async ({ page, backend }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  const { step } = await setup(backend)
  await stubSaveDialog(page)
  async function open() {
    await page.goto('/')
    await page.getByText('Publishing', { exact: true }).click()
    await page.getByText('Clean customers', { exact: true }).first().click()
  }
  await open()

  const runs = page.getByRole('button', { name: /^Runs/ })
  const output = page.getByTestId('publish-output').first()
  const publish = output.getByRole('button', { name: 'Publish output' })
  await runs.click()
  await expect(output).toContainText('Not run yet.')
  await expect(publish).toHaveAttribute('aria-disabled', 'true')
  await expect(publish).toHaveAccessibleDescription('Not run yet.')
  await publish.focus()
  await page.keyboard.press('Enter')
  expect(await saveCalls(page)).toBe(0)
  await shot(page, '1-never-run')

  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(output).toContainText('Ready to publish · run ')
  await expect(publish).toHaveAttribute('aria-disabled', 'false')
  await shot(page, '2-ready')

  // Cancelling the dialog changes nothing and keeps focus.
  await publish.focus()
  await page.keyboard.press('Enter')
  await expect.poll(() => saveCalls(page)).toBe(1)
  await expect(publish).toBeFocused()
  await expect(output).toContainText('Ready to publish')

  const file = test.info().outputPath('published.csv') // not in the private data folder
  await saveAs(page, file)
  await page.keyboard.press('Enter')
  await expect(output).toContainText(/Published .* to published\.csv/)
  await expect(publish).toBeFocused()
  const written = readFileSync(file, 'utf8')
  expect(written.trim().split('\n')).toHaveLength(151)
  expect(written).toContain('149,name 149\n')
  await shot(page, '3-published')

  // A write that cannot happen is reported, with nothing replaced.
  await saveAs(page, test.info().outputPath('no-such-folder', 'out.csv'))
  await page.keyboard.press('Enter')
  await expect(output).toContainText('Couldn’t publish. No file was written.')
  await expect(output.getByRole('button', { name: 'Copy details' })).toBeVisible()
  await expect(output.getByRole('button', { name: 'Try again' })).toBeVisible()
  await shot(page, '4-write-failed')

  await step('Upper name', { op: 'uppercase', column: 'name' })
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await expect(output).toContainText('Out of date. Run again. Steps changed.')
  await expect(output).not.toContainText('Couldn’t publish')
  await expect(output).toContainText(/Last published .* to published\.csv/)
  await expect(publish).toHaveAttribute('aria-disabled', 'true')
  const before = await saveCalls(page)
  await publish.click({ force: true })
  expect(await saveCalls(page)).toBe(before)
  expect(readFileSync(file, 'utf8')).toBe(written)
  await shot(page, '5-out-of-date')

  // The state and the last published file survive reopening.
  await open()
  await runs.click()
  await expect(output).toContainText('Out of date. Run again. Steps changed.')
  await expect(output).toContainText(/Last published .* to published\.csv/)

  await step('Impossible rule', { op: 'assert', params: { check: 'row_count', min: 1000 } })
  await open()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await runs.click()
  await expect(output).toContainText('Rejected candidate. Not published.')
  await expect(publish).toHaveAttribute('aria-disabled', 'true')
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeVisible()
  await expect(page.getByTestId('publish-output')).toHaveCount(2)
  expect(readFileSync(file, 'utf8')).toBe(written)

  await page.evaluate(() => { document.documentElement.dataset.theme = 'light' })
  for (const width of [1024, 800]) {
    await page.setViewportSize({ width, height: 800 })
    await expect(page.getByTestId('publish-output').last()).toBeVisible()
    await shot(page, `6-rejected-light-${width}`)
  }
  expect(errors).toEqual([])
})
