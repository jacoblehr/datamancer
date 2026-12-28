import { expect, test } from './fixtures'

test('the command palette can open project resources with the sidebar collapsed', async ({ page, backend }) => {
  void backend
  await page.addInitScript(() => localStorage.setItem('workspace-sidebar-collapsed', '1'))
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Show project sidebar' })).toBeVisible()

  await page.keyboard.press('Control+k')
  const palette = page.getByRole('dialog', { name: 'Command palette' })
  const search = palette.getByRole('combobox', { name: 'Search workflows, datasets and actions' })
  await search.fill('Monthly orders (sample)')
  await expect(palette.getByRole('option', { name: /Monthly orders \(sample\)/ })).toBeVisible()

  await search.fill('price-list.csv')
  await palette.getByRole('option', { name: /^price-list\.csv / }).click()
  const tab = page.getByRole('tab', { name: 'price-list.csv', selected: true })
  await expect(tab).toBeVisible()

  // Check the glyph, not just its click target, against the tab and lead icon.
  for (const name of ['price-list.csv', 'Monthly orders (sample)']) {
    const item = page.getByRole('tab', { name, exact: true })
    await item.hover()
    const centre = ({ y, height }: { y: number; height: number }) => y + height / 2
    const glyph = page.getByRole('button', { name: `Close ${name}`, exact: true }).locator('svg')
    const midpoint = centre((await glyph.boundingBox())!)
    expect(Math.abs(midpoint - centre((await item.boundingBox())!))).toBeLessThan(1)
    expect(Math.abs(midpoint - centre((await item.locator('svg').boundingBox())!))).toBeLessThan(1)
  }
})
