import { mkdirSync, readdirSync, renameSync } from 'node:fs'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

// Method: a 130-row CSV where every code is padded (whitespace on all rows, so
// the second page holds the match past row 100), and the last row repeats id 40
// exactly, giving one duplicate pair. Each step is driven by keyboard focus and
// Enter, and focus and counts are asserted at each step.
const SHOT_DIR = process.env.AFFECTED_SHOT_DIR ?? '/home/jake/.cache/datamancer-work/affected-rows-shots'

async function importAffectedDataset(backend: { port: number; token: string; dataDir: string }) {
  const base = `http://127.0.0.1:${backend.port}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const created = await fetch(`${base}/projects`, { method: 'POST', headers, body: JSON.stringify({ name: 'Affected rows checks' }) })
  expect(created.ok).toBe(true)
  const project = await created.json() as { id: string }
  const rows = Array.from({ length: 130 }, (_, i) => {
    const id = i === 129 ? 40 : i + 1
    return `${id}, AC-${id} `
  })
  const filePath = join(backend.dataDir, 'affected.csv')
  await writeFile(filePath, ['id,code', ...rows].join('\n'))
  const imported = await fetch(`${base}/import`, { method: 'POST', headers,
    body: JSON.stringify({ projectId: project.id, source: { type: 'file', filePath } }) })
  expect(imported.ok).toBe(true)
}

async function openProfile(page: Page) {
  await page.goto('/')
  await page.getByText('Affected rows checks', { exact: true }).click()
  await page.getByRole('button', { name: /^affected\.csv / }).click()
  const profileTab = page.getByRole('tab', { name: 'Profile' })
  await profileTab.focus()
  await page.keyboard.press('Enter')
  await expect(profileTab).toHaveAttribute('aria-selected', 'true')
}

test('keyboard-only: open, page, return and focus; duplicate twins shown together', async ({ page, backend }) => {
  await importAffectedDataset(backend)
  await openProfile(page)

  const whitespaceOpener = page.getByRole('button', { name: /^View affected rows: 130 rows in "code"/ })
  await whitespaceOpener.focus()
  await page.keyboard.press('Enter')

  const heading = page.getByRole('heading', { name: /^Affected rows: 130 rows in "code"/ })
  await expect(heading).toBeFocused()
  await expect(page.getByText('130 rows in affected.csv')).toBeVisible()
  await expect(page.getByText('Rows 1–100 of 130')).toBeVisible()
  // The first page has no previous page: the end is aria-disabled, and the button stays in place.
  await expect(page.getByRole('button', { name: 'Previous page' })).toHaveAttribute('aria-disabled', 'true')

  // Page two holds snapshot rows 101 to 130, including the twin at row 130 (id 40).
  const next = page.getByRole('button', { name: 'Next page' })
  await next.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Rows 101–130 of 130')).toBeVisible()
  await expect(page.getByRole('cell', { name: '130', exact: true })).toBeVisible()
  await expect(page.getByRole('cell').filter({ hasText: 'AC-40' })).toHaveCount(1)

  // Back to profile returns focus to the same issue button.
  const back = page.getByRole('button', { name: 'Back to profile' })
  await back.focus()
  await page.keyboard.press('Enter')
  await expect(whitespaceOpener).toBeFocused()

  // The duplicate observation lists both twins, counted as group members.
  const duplicateOpener = page.getByRole('button', { name: /^View affected rows: 2 rows are exact duplicates of another row \(1 extra copy\)/ })
  await duplicateOpener.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: /^Affected rows: 2 rows are exact duplicates/ })).toBeFocused()
  await expect(page.getByText('2 rows in affected.csv')).toBeVisible()
  await expect(page.getByRole('cell').filter({ hasText: 'AC-40' })).toHaveCount(2)
})

test('failure state shows its text, and retry keeps focus until the rows load', async ({ page, backend }) => {
  await importAffectedDataset(backend)
  await openProfile(page)
  // Move the immutable snapshot files away after the profile loaded, so the rows query fails.
  const snapshots = (readdirSync(backend.dataDir, { recursive: true }) as string[])
    .filter((file) => file.endsWith('.parquet'))
    .map((file) => join(backend.dataDir, file))
  for (const file of snapshots) renameSync(file, `${file}.away`)
  const opener = page.getByRole('button', { name: /^View affected rows: 130 rows in "code"/ })
  await opener.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('Couldn’t load the affected rows.')).toBeVisible()
  const retry = page.getByRole('button', { name: 'Try again' })
  await retry.focus()
  await expect(retry).toBeFocused()

  // A retry that fails again leaves focus on the button.
  await page.keyboard.press('Enter')
  await expect(page.getByText('Couldn’t load the affected rows.')).toBeVisible()
  await expect(retry).toBeFocused()

  // A retry that succeeds removes the button, so focus moves to the heading.
  for (const file of snapshots) renameSync(`${file}.away`, file)
  await page.keyboard.press('Enter')
  await expect(page.getByText('Rows 1–100 of 130')).toBeVisible()
  await expect(retry).toHaveCount(0)
  await expect(page.getByRole('heading', { name: /^Affected rows: 130/ })).toBeFocused()
})

for (const width of [800, 1024, 1440]) {
  for (const theme of ['dark', 'light'] as const) {
    test(`screenshot ${width}px ${theme}`, async ({ page, backend }) => {
      mkdirSync(SHOT_DIR, { recursive: true })
      await page.addInitScript((value) => { localStorage.setItem('datamancer-theme', value) }, theme)
      // Open at 1440px, where the sidebar lists the dataset; the target width is applied once the explorer is open, since the sidebar collapses below it.
      await importAffectedDataset(backend)
      await openProfile(page)
      await page.setViewportSize({ width, height: 900 })
      await page.getByRole('button', { name: /^View affected rows: 130 rows in "code"/ }).click()
      await expect(page.getByRole('heading', { name: /^Affected rows: 130/ })).toBeFocused()
      await page.screenshot({ path: join(SHOT_DIR, `affected-${width}-${theme}.png`), fullPage: true })
    })
  }
}
