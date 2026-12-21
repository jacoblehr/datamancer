import { expect, test } from '@playwright/test'

test.use({ launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] } })

test('vertical overflow does not change scroll pane width', async ({ page }) => {
  // Load the app stylesheet without starting the desktop bridge.
  await page.route('**/scrollbar-test', (route) => route.fulfill({
    contentType: 'text/html',
    body: '<!doctype html><link rel="stylesheet" href="/src/index.css">',
  }))
  await page.goto('/scrollbar-test')
  for (const overflowClass of ['overflow-auto', 'overflow-y-auto']) {
    const { before, after, scrolled } = await page.evaluate((className) => {
      const pane = document.createElement('div')
      pane.className = className
      pane.style.cssText = 'width: 200px; height: 100px'
      const content = document.createElement('div')
      content.style.height = '50px'
      pane.append(content)
      document.body.append(pane)
      const before = pane.clientWidth
      content.style.height = '200px'
      const after = pane.clientWidth
      pane.scrollTop = 50
      const scrolled = pane.scrollTop
      pane.remove()
      return { before, after, scrolled }
    }, overflowClass)
    expect(after, overflowClass).toBe(before)
    expect(scrolled, overflowClass).toBe(50)
  }
})
