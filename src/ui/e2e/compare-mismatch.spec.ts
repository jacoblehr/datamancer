import { writeFileSync } from 'node:fs'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

/** Writes two JSON exports and stands in for the native file dialog that picks them. */
async function openSetup(page: Page, dir: string, legacy: object[], replacement: object[]) {
  const paths = [join(dir, 'legacy.json'), join(dir, 'replacement.json')]
  writeFileSync(paths[0], JSON.stringify(legacy))
  writeFileSync(paths[1], JSON.stringify(replacement))
  await page.addInitScript((files) => {
    const internals = (window as unknown as { __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> } }).__TAURI_INTERNALS__
    const invoke = internals.invoke.bind(internals)
    internals.invoke = async (cmd, args) => cmd === 'plugin:dialog|open' ? files.shift() : invoke(cmd, args)
  }, paths)
  await page.goto('/')
  await page.getByRole('button', { name: 'Compare two exports', exact: true }).click()
  const setup = page.getByRole('dialog', { name: 'Compare two exports' })
  await setup.getByRole('button', { name: 'Choose legacy export' }).click()
  await setup.getByRole('button', { name: 'Choose replacement export' }).click()
  await setup.getByRole('button', { name: 'Review keys and fields' }).click()
  await setup.getByLabel('Legacy key 1').selectOption('id')
  await setup.getByLabel('Replacement key 1').selectOption('id')
  await expect(setup.getByRole('button', { name: 'Open comparison' })).toBeEnabled()
  return setup
}

async function runComparison(page: Page) {
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
}

test('text against numbers and dates is warned, read on request, previewed and run', async ({ page, backend }) => {
  const setup = await openSetup(page, backend.dataDir,
    [{ id: 1, total: 10, whole: 1, shipped: '2025-04-03' }, { id: 2, total: 15, whole: 2, shipped: '2025-05-06' }],
    [{ id: 1, total: '10', whole: 1.5, shipped: '03/04/2025' }, { id: 2, total: ' 15 ', whole: 2.5, shipped: '06/05/2025' }])
  const footer = setup.locator('#compare-will-fail')
  await expect(footer).toHaveText('2 fields will make this comparison fail. Fix them or set them to Not compared.')
  await expect(setup.getByText('This comparison will fail. “total” is a number in Legacy, but text in Replacement.')).toBeVisible()
  await expect(setup.getByText(/“whole” is/)).toHaveCount(0)

  const asNumber = setup.getByRole('button', { name: 'Read Replacement “total” as a number' })
  await asNumber.focus()
  await page.keyboard.press('Enter')
  await expect(setup.getByRole('button', { name: 'Undo' })).toBeFocused()
  await expect(setup.getByRole('table')).toContainText('Sample of total')
  await expect(setup.getByRole('row').filter({ hasText: '15' })).toBeVisible()
  await page.keyboard.press('Enter')
  await expect(asNumber).toBeFocused()
  await expect(footer).toContainText('2 fields')
  await page.keyboard.press('Enter')

  const asDate = setup.getByRole('button', { name: 'Read Replacement “shipped” as a date' })
  const preview = setup.getByRole('table').filter({ hasText: 'Sample of shipped' })
  await asDate.click()
  await expect(setup.getByRole('radio', { checked: true })).toHaveCount(0)
  await expect(preview).toHaveCount(0)
  await setup.getByRole('radio', { name: /^Day\/Month\/Year/ }).click()
  await expect(preview.getByRole('row').nth(1)).toHaveText(/03\/04\/2025\s*2025-04-03/)
  await setup.getByRole('button', { name: 'Undo' }).nth(1).click()
  await asDate.click()
  await setup.getByRole('radio', { name: /^Month\/Day\/Year/ }).click()
  await expect(preview.getByRole('row').nth(1)).toHaveText(/03\/04\/2025\s*2025-03-04/)
  await setup.getByRole('button', { name: 'Undo' }).nth(1).click()

  // Keyboard: arrows browse every order without applying; Space applies.
  await asDate.press('Enter')
  await page.keyboard.press('Tab')
  await page.keyboard.press('ArrowDown')
  await page.keyboard.press('ArrowDown')
  await expect(setup.getByRole('radio', { name: /^Year-Month-Day/ })).toBeChecked()
  await expect(preview).toHaveCount(0)
  await page.keyboard.press('Space')
  await expect(setup.getByText('Check the date order, fix the file, or undo.', { exact: false })).toBeVisible()
  await expect(footer).toHaveText('1 field will make this comparison fail. Fix it or set it to Not compared.')
  await setup.getByRole('button', { name: 'Undo' }).nth(1).click()
  await asDate.click()
  await setup.getByRole('radio', { name: /^Day\/Month\/Year/ }).click()
  await expect(preview).toBeVisible()
  await expect(footer).toHaveCount(0)

  for (const theme of ['dark', 'light']) {
    await page.evaluate((value) => document.documentElement.setAttribute('data-theme', value), theme)
    for (const width of [800, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      expect(await setup.evaluate((dialog) => [...dialog.querySelectorAll('div')].every((el) => el.scrollWidth <= el.clientWidth))).toBe(true)
    }
    await page.screenshot({ path: `test-results/compare-mismatch-${theme}.png`, animations: 'disabled' })
  }

  await setup.getByRole('button', { name: 'Open comparison' }).click()
  await expect(setup).toHaveCount(0)
  await runComparison(page)
  await expect(page.getByRole('heading', { name: 'Verified with blockers' })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'whole' })).toHaveCount(2)
  await expect(page.getByRole('row').filter({ hasText: /total|shipped/ })).toHaveCount(0)
})

test('an unreadable value fails the preview and the run in plain words', async ({ page, backend }) => {
  const setup = await openSetup(page, backend.dataDir,
    [{ id: 1, total: 150 }, { id: 2, total: 15 }],
    [{ id: 1, total: '1,50' }, { id: 2, total: '15' }])
  await setup.getByRole('button', { name: 'Read Replacement “total” as a number' }).click()
  await expect(setup.getByText('Some values can’t be read as numbers. Fix the file or undo.')).toBeVisible()
  await expect(setup.getByRole('button', { name: 'Retry preview' })).toBeVisible()
  await expect(setup.locator('#compare-will-fail')).toContainText('1 field will')
  await setup.getByRole('button', { name: 'Open comparison' }).click()
  await expect(setup).toHaveCount(0)
  await runComparison(page)
  await expect(page.getByText('Some values in “total” can’t be read as a number. Fix the file or change how the column is read.').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit field mapping' })).toBeVisible()
})

test('a mouse click applies an arrow-checked date order, and an impossible date fails in plain words', async ({ page, backend }) => {
  const setup = await openSetup(page, backend.dataDir,
    [{ id: 1, shipped: '2025-02-03', stamped: '2025-04-03' }],
    [{ id: 1, shipped: '31/02/2025', stamped: '2025-04-03 10:00:00' }])
  await expect(setup.getByText('This comparison will fail. “stamped” is a date in Legacy, but a date and time in Replacement. Choose another column or set this field to Not compared.')).toBeVisible()
  await setup.getByLabel('Replacement for stamped').selectOption('')

  const asDate = setup.getByRole('button', { name: 'Read Replacement “shipped” as a date' })
  const month = setup.getByRole('radio', { name: /^Month\/Day\/Year/ })
  // By the radio itself, then by its label text.
  for (const target of [month, setup.getByText('Month/Day/Year (12/31/2025)')]) {
    await asDate.press('Enter')
    await page.keyboard.press('Tab')
    await page.keyboard.press('ArrowDown')
    await expect(month).toBeChecked()
    await expect(setup.getByRole('button', { name: 'Undo' })).toHaveCount(0)
    await target.click()
    await setup.getByRole('button', { name: 'Undo' }).click()
    await asDate.click()
    await expect(setup.getByRole('radio', { checked: true })).toHaveCount(0)
    await asDate.click()
  }
  await asDate.click()
  await setup.getByRole('radio', { name: /^Day\/Month\/Year/ }).click()

  await setup.getByRole('button', { name: 'Open comparison' }).click()
  await expect(setup).toHaveCount(0)
  await page.evaluate(() => document.documentElement.setAttribute('data-theme', 'dark'))
  await runComparison(page)
  await expect(page.getByText('Some values in “shipped” can’t be read as a date. Fix the file or change how the column is read.').first()).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit field mapping' })).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: 'can’t be read as a date' }).first()).toHaveCSS('color', 'rgb(248, 113, 113)')
})
