import { mkdir, readdir, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import type { Locator, Page } from '@playwright/test'
import { expect, test } from './fixtures'

const csvPath = fileURLToPath(new URL('./fixtures/legacy-customers.csv', import.meta.url))
const screenshots = process.env.HOME_SCREENSHOTS
const layouts = [800, 1024, 1440]

async function bounds(locators: Locator[]) {
  return Promise.all(locators.map(async (locator) => {
    const box = await locator.boundingBox()
    if (!box) throw new Error('Expected a visible element')
    return box
  }))
}

// WCAG contrast of an element's text over the composited backgrounds behind it.
function contrast(locator: Locator) {
  return locator.evaluate((element) => {
    const context = document.createElement('canvas').getContext('2d', { willReadFrequently: true })!
    const paint = (color: string) => {
      context.fillStyle = color
      context.fillRect(0, 0, 1, 1)
    }
    const luminance = () => {
      const [r, g, b] = [...context.getImageData(0, 0, 1, 1).data].map((value) => {
        const channel = value / 255
        return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
      })
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
    }
    const chain: Element[] = []
    for (let node: Element | null = element; node; node = node.parentElement) chain.unshift(node)
    paint('white')
    for (const node of chain) paint(getComputedStyle(node).backgroundColor)
    const background = luminance()
    paint(getComputedStyle(element).color)
    const text = luminance()
    return (Math.max(text, background) + 0.05) / (Math.min(text, background) + 0.05)
  })
}

// The recommended tile: one unclipped line, level with its row, readable in both themes.
async function checkRecommendedSample(page: Page, width: number) {
  const samples = page.getByRole('region', { name: 'Samples' }).getByRole('button')
  const tile = page.getByRole('button', { name: 'Open sample', exact: true })
  const marker = tile.getByText('Start here', { exact: true })
  await expect(samples.first()).toHaveAccessibleName('Open sample')
  await expect(tile).toHaveAccessibleDescription('Start here Explore a customer export')
  await expect(tile).toHaveText(/^Open sample\s*Start here/, { useInnerText: true })
  for (const theme of ['dark', 'light']) {
    await page.evaluate((name) => { document.documentElement.dataset.theme = name }, theme)
    // Both rows: a stretched row would otherwise hide a taller first tile.
    const row = await bounds(await samples.all())
    for (const box of row) expect(box.height).toBe(row[4]!.height)
    expect(await tile.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
    const line = (await marker.boundingBox())!
    expect(line.y + line.height).toBeLessThanOrEqual(row[0]!.y + row[0]!.height)
    for (const state of ['rest', 'hover']) {
      if (state === 'hover') await tile.hover()
      else await page.mouse.move(0, 0)
      const label = await contrast(tile)
      const start = await contrast(marker)
      console.log(`contrast ${width}px ${theme} ${state}: Open sample ${label.toFixed(2)}, Start here ${start.toFixed(2)}, height ${row[0]!.height}`)
      expect(label).toBeGreaterThanOrEqual(4.5)
      expect(start).toBeGreaterThanOrEqual(4.5)
    }
    await page.mouse.move(0, 0)
    if (screenshots) await page.screenshot({ path: `${screenshots}/home-sample-${theme}-${width}.png` })
    // Tab order around the tile, and a brand ring while the keyboard is on it.
    const before = page.getByRole('button', { name: 'Try the invoice migration sample', exact: true })
    await before.focus()
    await page.keyboard.press('Tab')
    await expect(tile).toBeFocused()
    const brand = await marker.evaluate((el) => getComputedStyle(el).color)
    // Outside a 2px surface-coloured offset, so it stands clear of the brand border.
    const ring = `${brand} 0px 0px 0px 4px`
    await expect.poll(() => tile.evaluate((el) => getComputedStyle(el).boxShadow)).toContain(ring)
    console.log(`focus ${width}px ${theme}: ${await tile.evaluate((el) => getComputedStyle(el).boxShadow)}`)
    if (screenshots) await page.screenshot({ path: `${screenshots}/home-sample-focus-${theme}-${width}.png` })
    await page.keyboard.press('Tab')
    await expect(samples.nth(1)).toBeFocused()
    await expect.poll(() => tile.evaluate((el) => getComputedStyle(el).boxShadow)).not.toContain(ring)
    await page.keyboard.press('Shift+Tab')
    await expect(tile).toBeFocused()
    await page.keyboard.press('Shift+Tab')
    await expect(before).toBeFocused()
    await before.blur()
  }
  await page.evaluate(() => { delete document.documentElement.dataset.theme })
}

async function simulateDrag(page: Page, kind: 'enter' | 'drop', paths: string[], x: number, y: number) {
  await page.evaluate(({ kind, paths, x, y }) => {
    const shim = window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void }
    shim.__emitTauriEvent(`tauri://drag-${kind}`, { paths, position: { x, y } })
  }, { kind, paths, x, y })
}

const old = '2025-02-01T00:00:00Z'
const recent = '2025-03-01T00:00:00Z'
const projects = [
  { id: 'older', name: 'Old reconciliation', directory: '/old', createdAt: old, updatedAt: old },
  { id: 'recent', name: 'Fresh inventory', directory: '/recent', createdAt: old, updatedAt: recent },
]
const overviews = [{ projectId: 'older', datasets: 2, workflows: [
  { id: 'latest', name: 'Latest workflow', steps: 1, runs: 1, lastRun: { id: 'r2', status: 'failed', blocked: true, startedAt: recent, rowsOut: 0, drift: 0, emptied: 0 } },
  { id: 'earlier', name: 'Earlier workflow', steps: 1, runs: 1, lastRun: { id: 'r1', status: 'succeeded', startedAt: old, rowsOut: 4, drift: 0, emptied: 0 } },
] }]

for (const width of layouts) {
  test(`Home launcher at ${width}px`, async ({ page, backend }) => {
    let returning = false
    await page.exposeFunction('__homeState', () => returning ? { projects, overviews } : { projects: [], overviews: [] })
    await page.addInitScript(() => {
      // Install after the fixture's bridge regardless of the order of init scripts.
      document.addEventListener('DOMContentLoaded', () => {
        const shim = window as unknown as {
          __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
          __homeState: () => Promise<{ projects: unknown; overviews: unknown }>
        }
        const backendCall = shim.__datamancerBackend
        shim.__datamancerBackend = async (method, path, body) => {
          if (method === 'GET' && (path === '/projects' || path === '/projects/overview')) {
            const state = await shim.__homeState()
            return { ok: true, value: path === '/projects' ? state.projects : state.overviews }
          }
          return backendCall(method, path, body)
        }
      })
    })
    await page.setViewportSize({ width, height: 800 })
    await page.goto('/')
    const samples = page.getByRole('region', { name: 'Samples' }).getByRole('button')
    async function checkSampleGrid() {
      await expect(samples).toHaveCount(8)
      const boxes = await bounds(await samples.all())
      // Two rows of four.
      expect(new Set(boxes.map(({ y }) => y)).size).toBe(2)
      expect(new Set(boxes.map(({ x }) => x)).size).toBe(4)
      for (const box of boxes) {
        expect(box.x).toBeGreaterThanOrEqual(0)
        expect(box.x + box.width).toBeLessThanOrEqual(width)
      }
    }
    await expect(page.getByText('No projects yet')).toBeVisible()
    await checkSampleGrid()
    await checkRecommendedSample(page, width)
    const actions = ['Open file', 'Compare two exports', 'New project'].map((name) => page.getByRole('button', { name, exact: true }))
    const actionBounds = await bounds(actions)
    for (const box of actionBounds.slice(1)) {
      expect(Math.abs(box.width - actionBounds[0].width)).toBeLessThan(1)
      expect(box.height).toBe(actionBounds[0].height)
      expect(box.y).toBe(actionBounds[0].y)
    }
    if (screenshots) await page.screenshot({ path: `${screenshots}/home-first-${width}.png` })

    const nativeCalls: { cmd: string; args: unknown }[] = []
    await page.exposeFunction('__recordHomeCommand', (call: typeof nativeCalls[number]) => { nativeCalls.push(call) })
    await page.evaluate(() => {
      type Invoke = (cmd: string, args?: Record<string, unknown>) => Promise<unknown>
      const shim = window as unknown as { __TAURI_INTERNALS__: { invoke: Invoke }; __recordHomeCommand: (call: unknown) => Promise<void> }
      const invoke = shim.__TAURI_INTERNALS__.invoke
      shim.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
        if (cmd === 'plugin:dialog|open' || cmd === 'plugin:shell|open') {
          await shim.__recordHomeCommand({ cmd, args })
          return null
        }
        return invoke(cmd, args)
      }
    })
    await actions[0].focus()
    await page.keyboard.press('Enter')
    await expect.poll(() => nativeCalls).toMatchObject([{ cmd: 'plugin:dialog|open', args: { options: { filters: [{ extensions: ['csv', 'tsv', 'xlsx', 'json', 'parquet'] }] } } }])
    await expect(actions[0]).toBeEnabled()
    await actions[0].focus()
    await page.keyboard.press('Tab')
    await expect(actions[1]).toBeFocused()
    await page.keyboard.press('Space')
    await expect(page.getByRole('dialog', { name: 'Compare two exports' })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(actions[1]).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(actions[2]).toBeFocused()
    await page.keyboard.press('Enter')
    await expect.poll(() => nativeCalls[1]).toMatchObject({ cmd: 'plugin:dialog|open', args: { options: { directory: true } } })

    const about = page.getByRole('button', { name: 'About', exact: true })
    await expect(about).toBeEnabled()
    await expect(page.getByText('Local-first.', { exact: true })).toBeHidden()
    await about.press('Enter')
    const dialog = page.getByRole('dialog', { name: 'About Datamancer' })
    await expect(dialog).toContainText('Transform, compare and verify your data')
    await expect(dialog).toContainText('Local-first')
    await expect(dialog).toContainText('GNU Affero General Public License, version 3')
    const source = dialog.getByRole('link', { name: 'Source code and licence notices' })
    await expect(source).toHaveAttribute('href', 'https://github.com/jacoblehr/datamancer')
    await source.press('Enter')
    await expect.poll(() => nativeCalls[2]).toMatchObject({ cmd: 'plugin:shell|open', args: { path: 'https://github.com/jacoblehr/datamancer' } })
    await page.keyboard.press('Escape')
    await expect(about).toBeFocused()

    returning = true
    await page.reload()
    const rows = page.getByRole('region', { name: 'Recent projects' }).getByRole('listitem')
    await expect(rows).toHaveCount(2)
    await expect(rows.nth(0)).toContainText('Fresh inventory')
    await expect(rows.nth(0)).toContainText('No runs yet')
    await expect(rows.nth(1)).toContainText('Old reconciliation')
    await expect(rows.nth(1)).toContainText('Found blockers')
    await expect(rows.nth(1)).not.toContainText('Ran')
    const [first, second] = await bounds(await rows.all())
    expect(second.y).toBeGreaterThan(first.y)
    expect(second.width).toBe(first.width)
    await checkSampleGrid()
    if (screenshots) await page.screenshot({ path: `${screenshots}/home-returning-${width}.png` })
    void backend
  })
}

test('native drops anywhere on Home open one import, and unsupported drops create nothing', async ({ page, backend }) => {
  const headers = { Authorization: `Bearer ${backend.token}` }
  async function projectNames() {
    const response = await fetch(`http://127.0.0.1:${backend.port}/projects`, { headers })
    return ((await response.json()) as { name: string }[]).map((project) => project.name)
  }
  await page.setViewportSize({ width: 800, height: 800 })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Home' })).toBeVisible()
  const writes = await page.evaluateHandle(() => {
    const shim = window as unknown as { __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown> }
    const call = shim.__datamancerBackend
    const writes: string[] = []
    shim.__datamancerBackend = (method, path, body) => {
      if (method === 'POST') writes.push(path)
      return call(method, path, body)
    }
    return writes
  })
  const projectRoot = join(backend.dataDir, 'projects')
  await mkdir(projectRoot, { recursive: true })
  const legacyXls = join(backend.dataDir, 'legacy.xls')
  const directory = join(backend.dataDir, 'not-a-file.csv')
  await writeFile(legacyXls, 'Not an XLSX workbook')
  await mkdir(directory)
  for (const [path, message] of [
    [legacyXls, 'Choose a CSV, TSV, XLSX, JSON or Parquet file.'],
    [directory, 'Couldn’t open not-a-file.csv. Nothing was saved. Choose a regular file, not a folder or special file.'],
    [join(backend.dataDir, 'missing.csv'), 'Couldn’t open missing.csv. Nothing was saved. Could not access the selected file.'],
  ]) {
    await simulateDrag(page, 'enter', [path], 10, 10)
    await expect(page.getByText('Drop to open file')).toBeVisible()
    await simulateDrag(page, 'drop', [path], 10, 10)
    await expect(page.getByRole('alert')).toContainText(message)
    expect(await projectNames()).toEqual([])
    expect(await readdir(projectRoot)).toEqual([])
  }
  // The unsupported type is refused before the backend is asked.
  expect(await writes.jsonValue()).toEqual(Array<string>(2).fill('/import/validate-file'))

  const secondPath = fileURLToPath(new URL('./fixtures/replacement-customers.csv', import.meta.url))
  await simulateDrag(page, 'drop', [csvPath, secondPath], 10, 10)
  await expect(page.getByRole('alert')).toHaveText('Drop one file at a time.')
  expect(await projectNames()).toEqual([])
  await simulateDrag(page, 'enter', [csvPath], 790, 780)
  await expect(page.getByText('Drop to open file')).toBeVisible()
  await page.evaluate(({ csvPath }) => {
    const shim = window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void }
    const payload = { paths: [csvPath], position: { x: 790, y: 780 } }
    shim.__emitTauriEvent('tauri://drag-drop', payload)
    shim.__emitTauriEvent('tauri://drag-drop', payload)
  }, { csvPath })
  await expect(page.getByRole('heading', { name: 'legacy-customers.csv' })).toBeFocused()
  expect((await writes.jsonValue()).filter((path) => path === '/projects' || path === '/import')).toEqual(['/projects', '/import'])
  expect(await projectNames()).toEqual(['legacy-customers'])
  expect(await readdir(projectRoot)).toEqual(['legacy-customers'])
})

test('Home serializes Compare, file drops and other launch actions', async ({ page, backend }) => {
  const seed = await fetch(`http://127.0.0.1:${backend.port}/projects`, {
    method: 'POST', headers: { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ name: 'Existing project' }),
  })
  expect(seed.ok).toBe(true)
  let imports = 0
  let releaseImport!: () => void
  const delayed = new Promise<void>((resolve) => { releaseImport = resolve })
  await page.exposeFunction('__delayHomeImport', () => { imports++; return delayed })
  await page.goto('/')
  await page.evaluate(() => {
    const shim = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      __delayHomeImport: () => Promise<void>
    }
    const call = shim.__datamancerBackend
    shim.__datamancerBackend = async (method, path, body) => {
      if (method === 'POST' && path === '/import') await shim.__delayHomeImport()
      return call(method, path, body)
    }
  })
  const compare = page.getByRole('button', { name: 'Compare two exports', exact: true })
  const dialog = page.getByRole('dialog', { name: 'Compare two exports' })
  const project = page.getByRole('button', { name: 'Open Existing project', exact: true })
  await expect(project).toBeEnabled()
  // Ensure the native bridge listener is ready before the modal opens.
  await simulateDrag(page, 'enter', [csvPath], 10, 10)
  await expect(page.getByText('Drop to open file')).toBeVisible()
  await compare.click()
  await expect(dialog).toBeVisible()
  await simulateDrag(page, 'drop', [csvPath], 10, 10)
  await expect(dialog).toBeVisible()
  // The banner keeps an empty role="status" box mounted, so narrow to this message rather than every status region.
  await expect(page.getByRole('status').filter({ hasText: 'Opening file…' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()

  try {
    await compare.evaluate((button: HTMLButtonElement, path) => {
      const shim = window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void }
      shim.__emitTauriEvent('tauri://drag-drop', { paths: [path], position: { x: 10, y: 10 } })
      // Attempt to launch Compare before React can render the disabled button.
      button.click()
    }, csvPath)
    await expect.poll(() => imports).toBe(1)
    for (const button of [compare, project, page.getByRole('button', { name: 'Open sample', exact: true }),
      page.getByRole('button', { name: 'Open file', exact: true }), page.getByRole('button', { name: 'New project', exact: true })]) {
      await expect(button).toBeDisabled()
    }
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('heading', { name: 'Home' })).toBeVisible()
  } finally {
    releaseImport()
  }
  await expect(page.getByRole('button', { name: 'Back to Home' })).toBeVisible()
  expect(imports).toBe(1)
})
