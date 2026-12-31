import { mkdirSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { contrast } from './contrast'
import { expect, test, type Backend } from './fixtures'
import { previewPort } from './ports'

// Exercise the built frontend against the real engine through the test bridge.
test.use({ baseURL: `http://localhost:${previewPort}` })

// Method: a saved trim and dedup workflow runs on a first file, then on a
// second one with new, repeated and padded values. The result must list what is
// still wrong against the first run, open each line's rows from that run's
// output, and leave publishing alone.
const SHOT_DIR = process.env.EVIDENCE_SHOT_DIR

const HEADER = 'customer_id,name,email,plan,signup_date'
const FIRST = [HEADER,
  '00123,Ada Example,ada@example.test,basic,2025-01-04',
  ' 00124 ,Alan Example,alan@example.test,basic,2025-01-15',
  '0125,Edsger Example,,pro,2025-02-01',
  '00127,Margaret Example,,pro,2025-03-02',
  '00128,Linus Example,linus@example.test,basic,2025-03-08',
  '00128,Linus Example,linus@example.test,basic,2025-03-08',
].join('\n')
const SECOND = [HEADER,
  '00123,Ada Example,ada@example.test,basic,2025-01-04',
  ' 00124,Alan Example,alan@example.test,basic,2025-01-15',
  '00124,Alan Example,alan.new@example.test,pro,2025-05-02',
  '0125,Edsger Example,,pro,2025-02-01',
  'C-00126,Donald Example,donald@example.test,pro,2025-02-11',
  '00126,Donald Example , donald@example.test ,pro,2025-02-11',
  '00127 ,Margaret Example,   ,Basic,2025-03-02',
  '   ,Barbara Example,barbara@example.test,basic,2025-02-03',
  '00128,Linus Example,linus@example.test,basic,2025-03-08',
  '00128,Linus Example,linus@example.test,basic,2025-03-08',
  ',Katherine Example,,pro,2025-03-19',
  '129,Hedy Example,HEDY@example.test,pro,2025-04-01',
  '00130\t,Claude Example,claude@example.test,basic,2025-04-12',
  '00131,Frances Example,,basic,2025-04-13',
].join('\n')

async function setup(backend: Backend, firstCsv = FIRST) {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: body ? JSON.stringify(body) : undefined })
    expect(response.ok, `${response.status} ${path}`).toBe(true)
    return await response.json() as T
  }
  const first = join(backend.dataDir, 'first.csv')
  const second = join(backend.dataDir, 'second.csv')
  await writeFile(first, firstCsv)
  await writeFile(second, SECOND)
  const project = await request<{ id: string }>('POST', '/projects', { name: 'Observations' })
  const dataset = await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath: first } })
  const workflow = await request<{ id: string }>('POST', '/workflows', { projectId: project.id, name: 'Clean customers' })
  const step = (name: string, config: unknown) => request('POST', `/workflows/${workflow.id}/steps`, { type: 'transform', name, enabled: true, config })
  await step('Trim IDs', { op: 'trim', column: 'customer_id' })
  await step('Remove duplicates', { op: 'dedup_rows' })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: dataset.id } })
  const recipe = async () => {
    const saved = await request<{ version: number; recipeSha256: string; steps: unknown }>('GET', `/workflows/${workflow.id}`)
    return JSON.stringify([saved.version, saved.recipeSha256, saved.steps])
  }
  return { second, recipe }
}

/** Stands in for the file picker, and can hold back or fail the output check. */
async function stubNative(page: Page, openPath: string) {
  await page.addInitScript((path) => {
    const w = window as unknown as {
      __hold?: Promise<void>
      __fail?: boolean
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
    }
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd === 'plugin:dialog|open') return path
      if (String(args?.path).endsWith('/observations')) {
        await w.__hold
        if (w.__fail) throw { status: 500, message: 'injected' }
      }
      return invoke(cmd, args)
    }
  }, openPath)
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

async function open(page: Page) {
  await page.goto('/')
  await page.getByText('Observations', { exact: true }).click()
  await page.getByText('Clean customers', { exact: true }).first().click()
}

const run = (page: Page) => page.locator('[data-next-action="run"]').click()

test('a run lists what is still wrong and opens its rows', async ({ page, backend }) => {
  const { second, recipe } = await setup(backend)
  await stubNative(page, second)
  await open(page)

  const list = page.getByRole('region', { name: 'Still in the output' })
  const lines = list.getByRole('listitem').filter({ has: page.getByRole('button') })
  await run(page)
  await expect(lines.first()).toBeVisible()
  // No earlier run: nothing is compared.
  await expect(list.getByText(/last file/)).toHaveCount(0)
  await list.getByText(/^Fixed by your steps: \d+$/).click()
  await expect(list.getByText('customer_id · leading or trailing spaces')).toBeVisible()
  await shots(page, '1-first-run')

  await page.getByTestId('next-file').click()
  await page.getByRole('dialog').getByRole('button', { name: /^Import/ }).click()
  await expect(page.getByTestId('publish-output').getByText('second.csv is selected. Not run yet.')).toBeVisible()
  await page.evaluate(() => {
    const w = window as unknown as { __hold: Promise<void>; __release: () => void }
    w.__hold = new Promise((resolve) => { w.__release = resolve })
  })
  await run(page)
  await expect(list.getByText('Checking the output…')).toBeVisible()
  // The check never holds up publishing.
  await expect(page.getByText(/^Ready to publish/).first()).toBeVisible()
  await expect(page.getByRole('button', { name: /^Publish/ })).toBeEnabled()
  await shots(page, '2-checking')
  await page.evaluate(() => { (window as unknown as { __release: () => void }).__release() })

  const repeatButton = list.getByRole('button', { name: 'View affected rows: customer_id · repeated ID in 2 rows' })
  await expect(lines.first()).toContainText('customer_id · repeated ID in 2 rows')
  await expect(lines.first()).toContainText('new since last file')
  await expect(lines.first()).not.toContainText('00124')
  await expect(list.getByText(/more than last file/).first()).toBeVisible()
  await expect(list.getByText('customer_id · 1 value looks unlike the rest')).toBeVisible()
  await shots(page, '3-second-run')
  console.log((await lines.allInnerTexts()).map((text) => text.replace(/\s+/g, ' ')).join('\n'))
  console.log((await list.innerText()).split('\n')[1])

  for (const [label, text] of [['line', lines.first().locator('span').first()], ['change', lines.first().locator('span').nth(1)], ['open', lines.first().getByRole('button')]] as const) {
    for (const theme of ['dark', 'light']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      expect.soft(await contrast(text), `${label} ${theme}`).toBeGreaterThanOrEqual(4.5)
    }
  }
  await page.evaluate(() => { delete document.documentElement.dataset.theme })

  // Viewing adds no step. The run itself may save the input contract.
  const before = await recipe()

  const heading = page.getByRole('heading', { name: /^Affected rows:/ })
  const back = page.getByRole('button', { name: 'Back to results' })
  // Start with focus on the preceding run controls, not on the opener itself.
  await page.getByRole('button', { name: 'Details', exact: true }).focus()
  for (let i = 0; i < 5; i++) {
    await page.keyboard.press('Tab')
    if (await repeatButton.evaluate((el) => el === document.activeElement)) break
  }
  await expect(repeatButton).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(heading).toBeFocused()
  await expect(heading).toHaveText('Affected rows: customer_id · repeated ID')
  await expect(page.getByText('2 rows · Output of this run')).toBeVisible()
  const affected = page.getByRole('table').getByRole('row').filter({ has: page.getByRole('cell') })
  await expect(affected).toHaveCount(2)
  await expect(affected.nth(0).getByRole('cell', { name: '00124', exact: true })).toBeVisible()
  await expect(affected.nth(0).getByRole('cell', { name: 'alan@example.test', exact: true })).toBeVisible()
  await expect(affected.nth(1).getByRole('cell', { name: '00124', exact: true })).toBeVisible()
  await expect(affected.nth(1).getByRole('cell', { name: 'alan.new@example.test', exact: true })).toBeVisible()
  await shots(page, '4-rows')
  await page.keyboard.press('Shift+Tab')
  await expect(back).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(repeatButton).toBeFocused()

  // The other lines still open as many rows as they count and return focus.
  for (let i = 1; i < await lines.count(); i++) {
    const button = lines.nth(i).getByRole('button')
    const line = await lines.nth(i).locator('span').first().innerText()
    const count = Number(line.match(/(\d+) (?:rows?|values? looks? unlike the rest)$/)![1])
    const counted = count === 1 ? '1 row' : `${count} rows`
    await press(page, button)
    await expect(heading).toBeFocused()
    await expect(page.getByText(`${counted} · Output of this run`)).toBeVisible()
    await press(page, back)
    await expect(button).toBeFocused()
  }

  // Another view closes the rows.
  await press(page, lines.first().getByRole('button'))
  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(heading).toHaveCount(0)
  expect(await recipe()).toBe(before)
})

test('repeated ID rows span pages without changing the listed count', async ({ page, backend }) => {
  // Three more singletons than repeated rows keeps the repeated rows a minority.
  const rows = Array.from({ length: 207 }, (_, i) => {
    const id = i < 102 ? `R${i % 51}` : `U${i}`
    return `${id},Person ${i},person${i}@example.test,basic,2025-01-04`
  })
  await setup(backend, [HEADER, ...rows].join('\n'))
  await open(page)
  await run(page)
  await page.getByRole('button', { name: 'View affected rows: customer_id · repeated ID in 102 rows' }).click()
  const affected = page.getByRole('table').getByRole('row').filter({ has: page.getByRole('cell') })
  await expect(page.getByText('102 rows · Output of this run')).toBeVisible()
  await expect(page.getByText('Rows 1–100 of 102')).toBeVisible()
  await expect(affected).toHaveCount(100)
  await expect(affected.nth(0).getByRole('cell', { name: 'Person 0', exact: true })).toBeVisible()
  await expect(affected.nth(1).getByRole('cell', { name: 'Person 51', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Next page' }).click()
  await expect(page.getByText('Rows 101–102 of 102')).toBeVisible()
  await expect(affected).toHaveCount(2)
  await expect(affected.nth(0).getByRole('cell', { name: 'Person 50', exact: true })).toBeVisible()
  await expect(affected.nth(1).getByRole('cell', { name: 'Person 101', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Next page' })).toBeDisabled()
})

test('a failed output check can be retried and leaves publishing alone', async ({ page, backend }) => {
  const { second } = await setup(backend)
  await stubNative(page, second)
  await open(page)
  await page.evaluate(() => { (window as unknown as { __fail: boolean }).__fail = true })
  await run(page)
  const list = page.getByRole('region', { name: 'Still in the output' })
  await expect(list.getByText('Couldn’t check the output.')).toBeVisible()
  await expect(page.getByRole('button', { name: /^Publish/ })).toBeEnabled()
  await shots(page, '5-failed')
  await page.evaluate(() => { (window as unknown as { __fail: boolean }).__fail = false })
  await press(page, list.getByRole('button', { name: 'Try again' }))
  await expect(list.getByRole('listitem').first()).toBeVisible()
  await expect(list.getByRole('heading', { name: 'Still in the output' })).toBeFocused()
})
