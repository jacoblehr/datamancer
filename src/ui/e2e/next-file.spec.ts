import { mkdirSync, readFileSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, installCompareFixture, test, type Backend } from './fixtures'

// Method: the step rail is hidden throughout, so only the control under the run
// bar can choose a file. It is driven by keyboard after a pass, a publication,
// a rejected run and a failed run, in Data, Profile and Compare, with a
// cancelled picker and a file that cannot be opened in between.
const SHOT_DIR = process.env.NEXTFILE_SHOT_DIR

async function shots(page: Page, name: string) {
  for (const width of [800, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    const button = page.getByTestId('next-file')
    await expect(button).toBeInViewport({ ratio: 1 })
    // At most two lines: state and buttons, then the last publication or a message.
    const row = button.locator('xpath=ancestor::div[contains(@class,"border-t")][1]')
    expect((await row.boundingBox())!.height).toBeLessThanOrEqual(60)
    if (!SHOT_DIR) continue
    mkdirSync(SHOT_DIR, { recursive: true })
    for (const theme of ['dark', 'light']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      // Theme colours fade; a shot mid-fade shows neither theme.
      await page.screenshot({ path: join(SHOT_DIR, `${name}-${width}-${theme}.png`), animations: 'disabled' })
    }
    await page.evaluate(() => { delete document.documentElement.dataset.theme })
  }
}

const LONG_NEXT = `customers-${'regional-export-'.repeat(8)}next.csv`

async function setup(backend: Backend) {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const files = {
    'first.csv': 'id\n1\n2\n',
    'next.csv': 'id\n3\n4\n',
    'duplicate.csv': 'id\n7\n7\n',
    'text.csv': 'id\nseven\n',
    'broken.parquet': 'not parquet',
    [LONG_NEXT]: 'id\n5\n6\n',
  }
  for (const [name, text] of Object.entries(files)) await writeFile(join(backend.dataDir, name), text)
  const path = (name: string) => join(backend.dataDir, name)
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Next files' })
  const first = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath: path('first.csv') } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Check IDs' })
  for (const [name, config] of [
    ['Unique ID', { op: 'assert', params: { check: 'unique', columns: ['id'] } }],
    ['Read ID as number', { op: 'cast', column: 'id', params: { type: 'integer' } }],
  ] as const) await request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name, enabled: true, config })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: first.id } })
  const runCount = async () => (await request<unknown[]>('GET', `/workflows/${workflow.id}/runs?limit=50`)).length
  return { path, runCount }
}

/** Stands in for the native dialogs and counts how many pickers were opened. */
async function stubDialogs(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as {
      __openPath: string | null
      __savePath: string | null
      __opened: number
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> }
    }
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__opened = 0
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd === 'plugin:dialog|open') {
        w.__opened += 1
        await new Promise((resolve) => setTimeout(resolve, 100))
        return w.__openPath ?? null
      }
      if (cmd === 'plugin:dialog|save') return w.__savePath ?? null
      return invoke(cmd, args)
    }
  })
}

const answer = (page: Page, key: '__openPath' | '__savePath', value: string | null) =>
  page.evaluate(([name, path]) => { (window as unknown as Record<string, string | null>)[name!] = path ?? null }, [key, value] as const)
const opened = (page: Page) => page.evaluate(() => (window as unknown as { __opened: number }).__opened)

test('the next file can be chosen with the step rail hidden', async ({ page, backend }) => {
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.message))
  const { path, runCount } = await setup(backend)
  await stubDialogs(page)
  await page.addInitScript(() => localStorage.setItem('workflow-steps-hidden', '1'))
  await page.goto('/')
  await page.getByText('Next files', { exact: true }).click()
  await page.getByText('Check IDs', { exact: true }).first().click()

  const run = page.getByRole('button', { name: 'Run', exact: true })
  const choose = page.getByRole('button', { name: 'Run on a new file…' })
  const output = page.getByTestId('publish-output').first()
  await expect(run).toBeEnabled()
  await expect(choose).toHaveCount(0) // not before the first run
  await run.click()
  await expect(output).toContainText('Ready to publish')
  await expect(choose).toBeVisible()
  // Reachable by keyboard, straight after Publish output.
  await output.getByRole('button', { name: 'Publish output' }).focus()
  await page.keyboard.press('Tab')
  await expect(choose).toBeFocused()
  await shots(page, '1-passed')

  const published = test.info().outputPath('published.csv')
  await answer(page, '__savePath', published)
  await output.getByRole('button', { name: 'Publish output' }).click()
  await expect(output).toContainText('to published.csv')
  const before = readFileSync(published)
  await shots(page, '2-published')

  // A publish failure takes the second line, so the row stays two lines.
  await answer(page, '__savePath', join(backend.dataDir, 'refused.csv')) // the private data folder
  await output.getByRole('button', { name: 'Publish output' }).click()
  await expect(output.getByRole('button', { name: 'Copy details' })).toBeVisible()
  await shots(page, '2b-publish-refused')

  // A cancelled picker changes nothing, keeps focus and opens once.
  await choose.focus()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect.poll(() => opened(page)).toBe(1)
  await page.waitForTimeout(300)
  expect(await opened(page)).toBe(1)
  await expect(choose).toBeFocused()
  await expect(output).toContainText('to published.csv')

  const select = async (name: string) => {
    await answer(page, '__openPath', path(name))
    await choose.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('button', { name: 'Import snapshot' }).click()
    await expect(page.getByTitle(`${name} is selected. Not run yet.`)).toBeVisible()
    await expect(run).toBeFocused()
  }

  const runsBefore = await runCount()
  await select('next.csv')
  await expect(output).toContainText('Out of date. Run again. The input changed.')
  await expect(output).toContainText('Last published')
  await expect(output.getByRole('button', { name: 'Publish output' })).toHaveAttribute('aria-disabled', 'true')
  expect(await runCount()).toBe(runsBefore)
  await shots(page, '3-selected')

  // A file that cannot be opened leaves the selection and publish record alone.
  await answer(page, '__openPath', path('broken.parquet'))
  await choose.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('alert').filter({ hasText: 'Couldn’t open broken.parquet. The selected input is unchanged.' })).toBeVisible()
  await expect(choose).toBeFocused()
  await expect(output).toContainText('Last published')
  await expect(output).toContainText('Out of date. Run again. The input changed.')
  await shots(page, '4-failed-import')

  await select('duplicate.csv')
  await run.press('Enter')
  await expect(output).toContainText('Rejected candidate. Not published.')
  expect(readFileSync(published).equals(before)).toBe(true)
  await expect(choose).toBeVisible()
  await shots(page, '5-rejected')

  await select('text.csv')
  await run.press('Enter')
  await expect(output).toContainText(/Run failed|Rejected candidate/)
  await expect(choose).toBeVisible()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await shots(page, '6-failed-profile')

  // Reopened, there is no run bar, so the control has a row to itself.
  await page.reload()
  await page.getByText('Next files', { exact: true }).click()
  await page.getByText('Check IDs', { exact: true }).first().click()
  await expect(choose).toBeVisible()
  await shots(page, '7-reopened')

  // With the rail shown both controls work.
  await page.getByRole('button', { name: 'Show steps' }).click()
  await expect(page.getByRole('button', { name: 'Run on a new file…' })).toHaveCount(2)
  expect(errors).toEqual([])
})

test('Compare keeps the next file within reach', async ({ page, backend }) => {
  await installCompareFixture(backend)
  await page.addInitScript(() => localStorage.setItem('workflow-steps-hidden', '1'))
  await page.goto('/')
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await page.getByRole('button', { name: 'Open findings' }).first().click()
  await expect(page.locator('[data-compare-summary]')).toBeVisible()
  const choose = page.getByRole('button', { name: 'Run on a new file…' })
  await choose.focus()
  await expect(choose).toBeFocused()
  // Only the control: Compare says the result itself.
  await expect(page.getByRole('contentinfo')).toHaveText('Run on a new file…')
  await shots(page, '8-compare')
})

test('long file names keep the publish row to two lines', async ({ page, backend }) => {
  const { path } = await setup(backend)
  await stubDialogs(page)
  await page.addInitScript(() => localStorage.setItem('workflow-steps-hidden', '1'))
  await page.goto('/')
  await page.getByText('Next files', { exact: true }).click()
  await page.getByText('Check IDs', { exact: true }).first().click()
  const output = page.getByTestId('publish-output').first()
  const choose = page.getByTestId('next-file')
  const publish = output.getByRole('button', { name: 'Publish output' })
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(output).toContainText('Ready to publish')

  const published = test.info().outputPath(`published-${'quarterly-reconciliation-'.repeat(7)}final.csv`)
  const name = published.split('/').pop()!
  await answer(page, '__savePath', published)
  await publish.click()
  await expect(output).toContainText(`to ${name}`)

  /** The words and buttons are whole; only the file name gives way. */
  async function fits(words: (string | RegExp)[]) {
    for (const item of [publish, choose, ...words.map((text) => output.getByText(text))]) {
      await expect(item).toBeInViewport({ ratio: 1 })
      expect(await item.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    }
  }
  await page.setViewportSize({ width: 800, height: 900 })
  await fits([/^Published .* to $/])
  await expect(output.getByTitle(`${name} (${published})`)).toBeVisible()
  await shots(page, '9-long-published')

  await page.setViewportSize({ width: 800, height: 900 })
  await answer(page, '__openPath', path(LONG_NEXT))
  await choose.click()
  await page.getByRole('button', { name: 'Import snapshot' }).click()
  await expect(page.getByTitle(`${LONG_NEXT} is selected. Not run yet.`)).toBeVisible()
  await fits(['Out of date. Run again. The input changed.', /^Last published .* to $/, ' is selected. Not run yet.'])
  await expect(output.getByTitle(`${name} (${published})`)).toBeVisible()
  await shots(page, '10-long-selected')
})
