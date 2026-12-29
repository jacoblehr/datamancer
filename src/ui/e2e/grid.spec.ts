import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { expect, test } from './fixtures'

async function importGridDataset(backend: { port: number; token: string; dataDir: string }, csv: string) {
  const base = `http://127.0.0.1:${backend.port}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const created = await fetch(`${base}/projects`, { method: 'POST', headers, body: JSON.stringify({ name: 'Grid checks' }) })
  expect(created.ok).toBe(true)
  const project = await created.json() as { id: string }
  const filePath = join(backend.dataDir, 'wide-grid.csv')
  await writeFile(filePath, csv)
  const imported = await fetch(`${base}/import`, { method: 'POST', headers,
    body: JSON.stringify({ projectId: project.id, source: { type: 'file', filePath } }) })
  expect(imported.ok).toBe(true)
}

test('grid navigation uses literal column names and keeps a pin visible across a wide row', async ({ page, context, backend }) => {
  const extraColumns = Array.from({ length: 40 }, (_, index) => `field_${index}`)
  await importGridDataset(backend, [
    ['label', 'region::code', 'amount.usd', '__rowIndex', ...extraColumns].join(','),
    ['start', 'north', '12.5', 'original', ...extraColumns.map(() => 'value')].join(','),
  ].join('\n'))

  await page.goto('/')
  await page.getByText('Grid checks', { exact: true }).click()
  await page.getByRole('button', { name: /^wide-grid\.csv \d+ rows/ }).click()
  const grid = page.getByRole('region', { name: /^Data table\./ })
  await expect(grid.getByLabel('Cell __rowIndex: original')).toBeVisible()
  await grid.press('ArrowRight')
  await grid.press('ArrowRight')
  await expect(grid.getByLabel('Cell region::code: north')).toHaveClass(/ring-inset/)
  await expect(grid.getByLabel('Cell label: start')).not.toHaveClass(/ring-inset/)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await grid.press('Control+c')
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe('north')
  await grid.press('Enter')
  const detail = page.getByRole('dialog', { name: 'region::code' })
  await expect(detail.getByRole('region', { name: 'Full cell value' })).toHaveText('north')
  await page.keyboard.press('Escape')

  await grid.press('ArrowRight')
  await expect(grid.getByLabel('Cell amount.usd: 12.5')).toHaveClass(/ring-inset/)
  await grid.getByTitle('Inspect region::code').click()
  await page.getByRole('button', { name: 'Pin column', exact: true }).click()
  await expect(grid.getByLabel('Cell field_39: value')).toHaveCount(0)
  // A late profile opens the inspector and narrows the grid. Wait for that
  // layout before scrolling; otherwise the old maximum leaves the last cell clipped.
  await expect(page.getByRole('button', { name: 'Distribution and patterns in Profile' })).toBeVisible()
  await grid.evaluate((element) => { element.scrollLeft = element.scrollWidth })
  await expect(grid.getByLabel('Cell field_39: value')).toBeInViewport()
  await expect(grid.getByLabel('Cell region::code: north')).toBeInViewport()
})

test('the pager distinguishes pending and failed requests from rows already on screen', async ({ page, backend }) => {
  const pageErrors: Error[] = []
  page.on('pageerror', (error) => pageErrors.push(error))
  await importGridDataset(backend, ['label', ...Array.from({ length: 120 }, (_, i) => `record-${i + 1}`)].join('\n'))
  await page.goto('/')

  let releaseFirst!: () => void
  let releaseNext!: () => void
  let fail = false
  const firstPage = new Promise<void>((resolve) => { releaseFirst = resolve })
  const nextPage = new Promise<void>((resolve) => { releaseNext = resolve })
  await page.exposeFunction('allowGridPage', async (path: string) => {
    await (path.includes('offset=0&') ? firstPage : nextPage)
    return !fail
  })
  await page.evaluate(() => {
    const bridge = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      allowGridPage: (path: string) => Promise<boolean>
    }
    const invoke = bridge.__datamancerBackend
    bridge.__datamancerBackend = async (method, path, body) => {
      // Profiling is optional and must not interfere with reading rows.
      if (method === 'POST' && path.startsWith('/profile/')) {
        return { ok: false, value: { status: 503, message: 'Test: profile unavailable' } }
      }
      if (path.includes('/rows?offset=') && !(await bridge.allowGridPage(path))) {
        return { ok: false, value: { status: 503, message: 'Test: temporarily unavailable' } }
      }
      return invoke(method, path, body)
    }
  })

  const grid = page.getByRole('region', { name: /^Data table\./ })
  const loading = page.getByRole('status').filter({ hasText: 'Loading rows…' })
  try {
    // A project with data and no workflow opens straight onto the data.
    await page.getByText('Grid checks', { exact: true }).click()
    await expect(loading).toBeVisible()
    await expect(page.getByRole('table')).toHaveCount(0)
    releaseFirst()

    await expect(page.getByText('Rows 1-100 of 120', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: 'Next page' }).click()
    await expect(loading).toBeVisible()
    await expect(grid).toHaveAttribute('aria-busy', 'true')
    await expect(grid.getByLabel('Cell label: record-1', { exact: true })).toBeVisible()
    await expect(page.getByText(/^Rows \d+-\d+ of 120$/)).toHaveCount(0)
    releaseNext()

    await expect(page.getByText('Rows 101-120 of 120', { exact: true })).toBeVisible()
    fail = true
    await page.getByRole('button', { name: 'First page' }).click()
    await expect(page.getByRole('alert').filter({ hasText: 'Test: temporarily unavailable' })).toBeVisible()
    await expect(page.getByText('Page not loaded', { exact: true })).toBeVisible()
    await expect(grid.getByLabel('Cell label: record-101', { exact: true })).toBeVisible()
    await expect(page.getByText('Rows 1-20 of 120', { exact: true })).toHaveCount(0)

    fail = false
    const sort = grid.getByRole('button', { name: 'Sort by label', exact: true })
    await sort.click()
    await expect(sort).toHaveAttribute('title', 'Sorted A-Z, click for Z-A')
    await expect(page.getByText('Rows 1-100 of 120', { exact: true })).toBeVisible()
    await sort.click()
    await expect(sort).toHaveAttribute('title', 'Sorted Z-A, click to clear')
    await page.getByRole('button', { name: 'Clear sort', exact: true }).click()
    await expect(sort).toHaveAttribute('title', 'Sort by label')
    await expect(page.getByText('Rows 1-100 of 120', { exact: true })).toBeVisible()
    expect(pageErrors).toEqual([])
  } finally {
    releaseFirst()
    releaseNext()
  }
})

test('changing a query on page two requests page one once and still debounces search', async ({ page, backend }) => {
  await importGridDataset(backend, ['label', ...Array.from({ length: 120 }, (_, i) => `record-${i + 1}`)].join('\n'))
  await page.goto('/')
  await page.getByText('Grid checks', { exact: true }).click()

  const requests: { offset: number; search?: string }[] = []
  await page.exposeFunction('recordGridRequest', (request: (typeof requests)[number]) => { requests.push(request) })
  await page.evaluate(() => {
    const bridge = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      recordGridRequest: (request: { offset: number; search?: string }) => Promise<void>
    }
    const invoke = bridge.__datamancerBackend
    bridge.__datamancerBackend = async (method, path, body) => {
      if (path.includes('/rows?offset=')) {
        const url = new URL(path, window.location.origin)
        await bridge.recordGridRequest({ offset: Number(url.searchParams.get('offset')) })
      } else if (path.endsWith('/query')) {
        const { offset, search } = body as { offset: number; search?: string }
        await bridge.recordGridRequest({ offset, search })
      }
      return invoke(method, path, body)
    }
  })

  await page.getByRole('button', { name: /^wide-grid\.csv \d+ rows/ }).click()
  const nextPage = page.getByRole('button', { name: 'Next page' })
  await nextPage.click()
  await expect(page.getByText('Rows 101-120 of 120', { exact: true })).toBeVisible()
  requests.length = 0

  const start = Date.now()
  await page.clock.install({ time: start })
  await page.clock.pauseAt(start + 1000)
  const search = page.getByRole('textbox', { name: 'Search all rows' })
  await search.fill('rec')
  await page.clock.runFor(200)
  await search.fill('record')
  await page.clock.runFor(200)
  expect(requests).toEqual([])
  await page.clock.runFor(50)
  await expect(page.getByText('Matches 1-100 of 120', { exact: true })).toBeVisible()
  expect(requests).toEqual([{ offset: 0, search: 'record' }])
  await page.clock.resume()

  await nextPage.click()
  await expect(page.getByText('Matches 101-120 of 120', { exact: true })).toBeVisible()
  requests.length = 0
  await search.fill('record ')
  await expect(page.getByText('Matches 101-120 of 120', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Clear filter', exact: true }).click()
  await expect(page.getByText('Rows 1-100 of 120', { exact: true })).toBeVisible()
  expect(requests).toEqual([{ offset: 0 }])
})

test('a cell menu filters the grid to, or away from, its value', async ({ page, backend }) => {
  await importGridDataset(backend, ['region,amount', 'north,1', 'south,2', 'north,3', ',4'].join('\n'))
  await page.goto('/')
  await page.getByText('Grid checks', { exact: true }).click()
  await page.getByRole('button', { name: /^wide-grid\.csv \d+ rows/ }).click()
  const grid = page.getByRole('region', { name: /^Data table\./ })
  await grid.getByLabel('Cell region: south').click({ button: 'right' })
  const menu = page.getByRole('menu', { name: 'Actions for region = south' })
  await menu.getByRole('menuitem', { name: 'Hide this value' }).click()
  await expect(grid.getByLabel('Cell region: south')).toHaveCount(0)
  await expect(grid.getByLabel('Cell region: north')).toHaveCount(2)

  await grid.getByLabel('Cell region: north').first().click()
  await grid.press('Shift+F10')
  await page.getByRole('menu', { name: 'Actions for region = north' }).getByRole('menuitem', { name: 'Show only this value' }).click()
  await expect(grid.getByLabel(/^Cell amount: /)).toHaveCount(2)
  await expect(page.getByRole('menu')).toHaveCount(0)
})
