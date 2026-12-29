import type { Page } from '@playwright/test'
import { mkdir, readdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test, type Backend } from './fixtures'

// One export opens straight into the dataset explorer. These tests use the
// real backend and check the disk: no workflow or recipe may appear.

const csvPath = fileURLToPath(new URL('./fixtures/legacy-customers.csv', import.meta.url))
const screenshots = process.env.DATAMANCER_SCREENSHOTS

/** Recipe files across every project folder; the recipe is what a workflow is. */
async function recipeFiles(backend: Backend): Promise<string[]> {
  const root = join(backend.dataDir, 'projects')
  const entries = await readdir(root, { recursive: true }).catch(() => [])
  return entries.filter((entry) => /\.ya?ml$/.test(entry))
}

async function workflowCount(backend: Backend): Promise<number> {
  const response = await fetch(`http://127.0.0.1:${backend.port}/projects/overview`, { headers: { Authorization: `Bearer ${backend.token}` } })
  const overviews = await response.json() as { workflows: unknown[] | null }[]
  return overviews.reduce((count, overview) => count + (overview.workflows?.length ?? 0), 0)
}

/** Answer the native file picker with the given path, or cancel it with null. */
async function pickFile(page: Page, path: string | null) {
  await page.evaluate((selected) => {
    type Invoke = (cmd: string, args?: unknown) => Promise<unknown>
    const shim = window as unknown as { __TAURI_INTERNALS__: { invoke: Invoke }; __realInvoke?: Invoke }
    shim.__realInvoke ??= shim.__TAURI_INTERNALS__.invoke
    const real = shim.__realInvoke
    shim.__TAURI_INTERNALS__.invoke = async (cmd, args) => cmd === 'plugin:dialog|open' ? selected : real(cmd, args)
  }, path)
}

async function expectNoOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
}

/** Screenshots and a no-overflow check at every supported width and theme. */
async function capture(page: Page, name: string) {
  // Theme changes animate; a screenshot mid-transition shows neither theme.
  await page.addStyleTag({ content: '* { transition: none !important }' })
  for (const width of [800, 1024, 1440]) {
    await page.setViewportSize({ width, height: 800 })
    for (const theme of ['dark', 'light']) {
      await page.evaluate((value) => { document.documentElement.dataset.theme = value }, theme)
      await expectNoOverflow(page)
      if (screenshots) await page.screenshot({ path: `${screenshots}/${name}-${theme}-${width}.png` })
    }
  }
  await page.setViewportSize({ width: 1440, height: 900 })
}

test('the customer sample opens, profiles and returns by keyboard without a workflow', async ({ page, backend }) => {
  await page.goto('/')
  const tile = page.getByRole('button', { name: 'Open sample', exact: true })
  await expect(tile).toHaveAccessibleDescription('Start here Explore a customer export')
  await capture(page, 'home')
  await tile.focus()
  await page.keyboard.press('Enter')

  const heading = page.getByRole('heading', { name: 'customers.csv' })
  await expect(heading).toBeFocused()
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByText('12 rows · 5 cols').last()).toBeVisible()
  await expect(page.getByText('00123', { exact: true })).toBeVisible()
  await expect(page.getByText('123', { exact: true })).toBeVisible()
  await capture(page, 'explorer-data')

  // Data is the next stop, then Profile.
  await page.keyboard.press('Tab')
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toBeFocused()
  await page.keyboard.press('Tab')
  const profile = page.getByRole('tab', { name: 'Profile', exact: true })
  await expect(profile).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(profile).toBeFocused()
  await expect(page.getByText(/whitespace/i).filter({ visible: true }).first()).toBeVisible()
  await expect(page.getByText(/blank|null|empty|missing/i).filter({ visible: true }).first()).toBeVisible()
  await expect(page.getByText(/duplicate/i).filter({ visible: true }).first()).toBeVisible()
  await capture(page, 'explorer-profile')

  await page.getByRole('button', { name: 'Back to Home' }).focus()
  await page.keyboard.press('Enter')
  await expect(tile).toBeFocused()
  expect(await workflowCount(backend)).toBe(0)
  expect(await recipeFiles(backend)).toEqual([])

  // Reopening the project lands on the data, even with no tab left to restore.
  await page.evaluate(() => localStorage.clear())
  await page.reload()
  const row = page.getByRole('button', { name: 'Open Customer export' })
  await row.focus()
  await page.keyboard.press('Enter')
  await expect(heading).toBeFocused()
  await page.getByRole('button', { name: 'Back to Home' }).click()
  await expect(row).toBeFocused()
  expect(await workflowCount(backend)).toBe(0)
})

test('Open file shows the data; only explicit actions create a workflow', async ({ page, backend }) => {
  await page.goto('/')
  const open = page.getByRole('button', { name: 'Open file', exact: true })
  await pickFile(page, null)
  await open.focus()
  await page.keyboard.press('Enter')
  await expect(open).toBeFocused()

  await pickFile(page, csvPath)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'legacy-customers.csv' })).toBeFocused()
  expect(await workflowCount(backend)).toBe(0)
  expect(await recipeFiles(backend)).toEqual([])

  // A grid filter survives a visit to Profile.
  const search = page.getByRole('textbox', { name: /search/i }).first()
  await search.fill('a')
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  await page.getByRole('tab', { name: 'Data', exact: true }).click()
  await expect(search).toHaveValue('a')

  const compare = page.getByRole('button', { name: 'Compare with…' })
  await compare.focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Compare two exports' })
  await expect(dialog).toContainText('as imported')
  await page.keyboard.press('Escape')
  await expect(compare).toBeFocused()
  expect(await workflowCount(backend)).toBe(0)

  await page.getByRole('button', { name: 'New workflow from this data' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeVisible()
  await expect(page.getByRole('tab', { name: /Clean legacy-customers/ })).toBeFocused()
  expect(await workflowCount(backend)).toBe(1)

  await page.getByRole('button', { name: 'Back to Home' }).click()
  await expect(open).toBeFocused()
})

test('files that cannot be shown say why and leave no project behind', async ({ page, backend }) => {
  await page.goto('/')
  await mkdir(join(backend.dataDir, 'inputs'))
  const empty = join(backend.dataDir, 'inputs', 'empty.csv')
  const broken = join(backend.dataDir, 'inputs', 'broken.parquet')
  await writeFile(empty, '')
  await writeFile(broken, 'not parquet')
  const open = page.getByRole('button', { name: 'Open file', exact: true })
  const alert = page.getByRole('alert')

  await pickFile(page, empty)
  await open.click()
  await expect(alert).toContainText('Couldn’t open empty.csv. Nothing was saved. This file has no rows.')
  await expect(open).toBeFocused()
  await capture(page, 'error-empty')

  await pickFile(page, broken)
  await open.click()
  await expect(alert).toContainText('Couldn’t open broken.parquet. Nothing was saved.')
  await expect(open).toBeFocused()
  await capture(page, 'error-import')
  await expect(page.getByText('No projects yet')).toBeVisible()
  expect(await readdir(join(backend.dataDir, 'projects')).catch(() => [])).toEqual([])

  // A refused discard keeps the project, and the message must not deny it.
  await page.evaluate(() => {
    const shim = window as unknown as { __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown> }
    const call = shim.__datamancerBackend
    shim.__datamancerBackend = async (method, path, body) => {
      if (method !== 'DELETE' || !path.endsWith('?discard=true')) return call(method, path, body)
      shim.__datamancerBackend = call
      return { ok: false, value: { status: 409, message: 'Test: discard refused' } }
    }
  })
  await pickFile(page, broken)
  await open.click()
  await expect(alert).toContainText('Couldn’t open broken.parquet. The project “broken” was kept under Recent projects.')
  await expect(alert).not.toContainText('Nothing was saved')
  await expect(page.getByRole('button', { name: 'Open broken', exact: true })).toBeVisible()

  // Columns without rows is a readable file, not a failure.
  const headerOnly = join(backend.dataDir, 'inputs', 'header-only.csv')
  await writeFile(headerOnly, 'customer_id,name\n')
  await pickFile(page, headerOnly)
  await open.click()
  await expect(page.getByText('This file has no rows.')).toBeVisible()
  await expect(page.getByText('0 rows · 2 cols').last()).toBeVisible()
  await capture(page, 'header-only')
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  await expect(page.getByText('Could not load profile')).toHaveCount(0)
  await capture(page, 'header-only-profile')
  expect(await workflowCount(backend)).toBe(0)
})
