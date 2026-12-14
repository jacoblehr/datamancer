import { expect, test } from './fixtures'

test('the command palette can open project resources with the sidebar collapsed', async ({ page, backend }) => {
  void backend
  await page.addInitScript(() => localStorage.setItem('workspace-sidebar-collapsed', '1'))
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByRole('button', { name: 'Show project sidebar' })).toBeVisible()

  await page.keyboard.press('Control+k')
  const palette = page.getByRole('dialog', { name: 'Command palette' })
  const search = palette.getByRole('combobox', { name: 'Search workflows, datasets and actions' })
  await search.fill('Monthly orders (sample)')
  await expect(palette.getByRole('option', { name: /Monthly orders \(sample\)/ })).toBeVisible()

  await search.fill('price-list.csv')
  await palette.getByRole('option', { name: /^price-list\.csv / }).click()
  await expect(page.getByRole('tab', { name: 'price-list.csv', selected: true })).toBeVisible()
})
