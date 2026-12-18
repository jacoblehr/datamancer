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

  // The close button is centred on the tab, not pinned to its top edge.
  const tabBox = (await tab.boundingBox())!
  const closeBox = (await page.getByRole('button', { name: 'Close price-list.csv' }).boundingBox())!
  expect(Math.abs((closeBox.y + closeBox.height / 2) - (tabBox.y + tabBox.height / 2))).toBeLessThan(1.5)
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
