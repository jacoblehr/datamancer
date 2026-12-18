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

test('a step added blank is removed again if the user leaves it unconfigured', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText('12 enabled of 12')).toBeVisible()

  await page.getByRole('button', { name: 'Add step', exact: true }).first().click()
  await expect(page.getByText('13 enabled of 13')).toBeVisible()
  // The new step, below the fold, is scrolled into view.
  await expect(page.getByText('New step', { exact: true })).toBeInViewport()

  // Moving to another step without configuring it takes the blank step back out.
  await page.getByText('Trim whitespace', { exact: true }).click()
  await expect(page.getByText('12 enabled of 12')).toBeVisible()
  await expect(page.getByText('New step', { exact: true })).toHaveCount(0)
})
