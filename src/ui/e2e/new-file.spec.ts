import { mkdirSync, readFileSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test, type Backend } from './fixtures'

// Method: a trim and a unique rule on customer_id, run once. Then new files are
// chosen: one without the unused notes column, one with the used column
// renamed, one with a duplicate ID. Native dialogs are stood in for by paths.
const SHOT_DIR = process.env.NEWFILE_SHOT_DIR

/** Screenshots at each supported width and theme; focus is left alone. */
async function shots(page: Page, name: string) {
  if (!SHOT_DIR) return
  mkdirSync(SHOT_DIR, { recursive: true })
  // Theme colours fade; a shot mid-fade shows neither theme.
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

async function setup(backend: Backend) {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const files = {
    'first.csv': 'customer_id,notes\n 00123 ,a\n123,b\n',
    'next.csv': 'customer_id,score\n 00124 ,7\n125,8\n',
    'renamed.csv': 'account_id,notes\n1,a\n',
    'duplicate.csv': 'customer_id\n7\n 7 \n',
  }
  for (const [name, text] of Object.entries(files)) await writeFile(join(backend.dataDir, name), text)
  const path = (name: string) => join(backend.dataDir, name)
  const project = await request<{ id: string }>('POST', '/projects', { name: 'New files' })
  const first = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath: path('first.csv') } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Clean customers' })
  for (const [name, config] of [
    ['Trim customer ID', { op: 'trim', column: 'customer_id' }],
    ['Unique customer ID', { op: 'assert', params: { check: 'unique', columns: ['customer_id'] } }],
  ] as const) await request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name, enabled: true, config })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: first.id } })
  const runCount = async () => (await request<unknown[]>('GET', `/workflows/${workflow.id}/runs?limit=50`)).length
  return { path, runCount }
}

/** Stands in for the native dialogs: each answers with a value set on the page. */
async function stubDialogs(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as {
      __openPath: string | null
      __savePath: string | null
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> }
    }
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd === 'plugin:dialog|open') return w.__openPath ?? null
      if (cmd === 'plugin:dialog|save') return w.__savePath ?? null
      return invoke(cmd, args)
    }
  })
}

const answer = (page: Page, key: '__openPath' | '__savePath', value: string | null) =>
  page.evaluate(([name, path]) => { (window as unknown as Record<string, string | null>)[name!] = path ?? null }, [key, value] as const)

test('a saved workflow runs on new files', async ({ page, backend }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  const { path, runCount } = await setup(backend)
  await stubDialogs(page)
  await page.goto('/')
  await page.getByText('New files', { exact: true }).click()
  await page.getByText('Clean customers', { exact: true }).first().click()

  const run = page.getByRole('button', { name: 'Run', exact: true })
  // The rail's control; next-file.spec.ts covers the one under the run bar.
  const choose = page.getByRole('group', { name: 'Next run inputs' }).getByRole('button', { name: 'Run on a new file…' })
  const output = page.getByTestId('publish-output').first()
  await run.click()
  await expect(output).toContainText('Ready to publish')
  const published = test.info().outputPath('published.csv') // not in the private data folder
  await answer(page, '__savePath', published)
  await output.getByRole('button', { name: 'Publish output' }).click()
  await expect(output).toContainText('to published.csv')
  const before = readFileSync(published)

  // A cancelled picker changes nothing and keeps focus.
  await choose.focus()
  await page.keyboard.press('Enter')
  await expect(choose).toBeFocused()

  const select = async (name: string) => {
    await answer(page, '__openPath', path(name))
    await choose.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('button', { name: 'Import snapshot' }).click()
    await expect(page.getByText(`${name} is selected. Not run yet.`).first()).toBeVisible()
    await expect(run).toBeFocused()
  }

  await select('next.csv')
  await expect(output).toContainText('Out of date. Run again. The input changed.')
  await expect(output).toContainText('Last published')
  await shots(page, '1-selected')
  await run.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText(/next\.csv · run /)).toBeVisible()
  // The bar counts the column changes; Details names them.
  await expect(page.getByRole('button', { name: /1 left out · 1 new column/ })).toBeVisible()
  await page.getByRole('button', { name: /1 left out/ }).click()
  await expect(page.getByText('Not in this file (not used): notes').first()).toBeVisible()
  await expect(page.getByText('New in this file: score').first()).toBeVisible()
  await expect(page.getByText('The output no longer includes: notes').first()).toBeVisible()
  await shots(page, '2b-details')
  await page.getByRole('button', { name: /^Runs/ }).click()
  // Narrow, the run bar and the publish row are each two lines at most.
  await page.setViewportSize({ width: 800, height: 900 })
  const bar = page.getByRole('status').filter({ has: page.getByRole('button', { name: 'Details' }) })
  for (const row of [bar, output]) expect((await row.boundingBox())!.height).toBeLessThanOrEqual(56)
  await page.setViewportSize({ width: 1440, height: 900 })
  await expect(output).toContainText('Ready to publish')
  await shots(page, '2-ran-without-unused')

  await select('renamed.csv')
  const runsBefore = await runCount()
  await run.focus()
  await page.keyboard.press('Enter')
  const heading = page.getByRole('heading', { name: 'Columns need attention' })
  await expect(heading).toBeFocused()
  await expect(page.getByText('This run did not start.')).toBeVisible()
  await expect(page.getByText('used by Trim customer ID, Unique customer ID')).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Source for customer_id' })).toHaveValue('')
  await expect(page.getByText('“customer_id” is not in this file. Choose the matching column, or choose another input.')).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Copy details' })).toBeFocused()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('combobox', { name: 'Source for customer_id' })).toBeFocused()
  await shots(page, '3-review')
  await page.getByRole('button', { name: 'Cancel', exact: true }).focus()
  await page.keyboard.press('Enter')
  await expect(run).toBeFocused()
  expect(await runCount()).toBe(runsBefore)

  await select('duplicate.csv')
  await run.focus()
  await page.keyboard.press('Enter')
  await expect(output).toContainText('Rejected candidate. Not published.')
  expect(readFileSync(published).equals(before)).toBe(true)
  await shots(page, '4-rejected')

  // A file that cannot be opened leaves the selection alone.
  await answer(page, '__openPath', path('missing.parquet'))
  await choose.click()
  await expect(page.getByRole('alert').filter({ hasText: 'Couldn’t open missing.parquet. The selected input is unchanged.' })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Primary input' }).locator('option:checked')).toContainText('duplicate')

  await page.getByRole('button', { name: /^Runs/ }).click()
  await expect(page.getByRole('heading', { name: 'History' })).toBeVisible()
  await expect(page.getByRole('listitem').filter({ hasText: 'Not in this file (not used): notes' }).first()).toBeVisible()
  // The history row agrees with the summary and never calls a lacking file an exact match.
  const lacking = page.getByRole('listitem').filter({ hasText: 'Not in this file (not used): notes' }).filter({ hasText: 'rows in' }).first()
  await expect(lacking).toContainText('Matched 1/2 columns · not in this file: notes')
  await expect(lacking).not.toContainText('columns matched exactly')
  await shots(page, '5-history')
  // Reopened, the workflow keeps its steps, its selection and what each run listed.
  await page.reload()
  await page.getByText('New files', { exact: true }).click()
  await page.getByText('Clean customers', { exact: true }).first().click()
  await expect(page.getByRole('combobox', { name: 'Primary input' }).locator('option:checked')).toContainText('duplicate')
  await expect(page.getByText('Trim customer ID', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: /^Runs/ }).click()
  await expect(page.getByRole('listitem').filter({ hasText: 'Not in this file (not used): notes' }).first()).toBeVisible()
  expect(errors).toEqual([])
})
