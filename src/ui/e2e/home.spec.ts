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
    async function checkSampleRow() {
      await expect(samples).toHaveCount(6)
      const boxes = await bounds(await samples.all())
      expect(new Set(boxes.map(({ y }) => y)).size).toBe(1)
      expect(boxes[0].x).toBeGreaterThanOrEqual(0)
      expect(boxes.at(-1)!.x + boxes.at(-1)!.width).toBeLessThanOrEqual(width)
    }
    await expect(page.getByText('No projects yet')).toBeVisible()
    await checkSampleRow()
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
    await expect.poll(() => nativeCalls).toMatchObject([{ cmd: 'plugin:dialog|open', args: { options: { filters: [{ extensions: expect.arrayContaining(['csv', 'tsv']) }] } } }])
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
    await checkSampleRow()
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
  await simulateDrag(page, 'enter', ['/tmp/unsupported.txt'], 10, 10)
  await expect(page.getByText('Drop to open file')).toBeVisible()
  await simulateDrag(page, 'drop', ['/tmp/unsupported.txt'], 10, 10)
  await expect(page.getByRole('alert')).toHaveText('Choose a CSV, TSV, XLSX, XLS, JSON or Parquet file.')
  expect(await writes.jsonValue()).toEqual([])
  expect(await projectNames()).toEqual([])

  const secondPath = fileURLToPath(new URL('./fixtures/replacement-customers.csv', import.meta.url))
  await simulateDrag(page, 'enter', [csvPath, secondPath], 790, 780)
  await expect(page.getByText('Drop to open file')).toBeVisible()
  await page.evaluate(({ csvPath, secondPath }) => {
    const shim = window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void }
    const payload = { paths: [csvPath, secondPath], position: { x: 790, y: 780 } }
    shim.__emitTauriEvent('tauri://drag-drop', payload)
    shim.__emitTauriEvent('tauri://drag-drop', payload)
  }, { csvPath, secondPath })
  await expect(page.getByRole('button', { name: 'All projects' })).toBeVisible()
  expect((await writes.jsonValue()).filter((path) => path === '/projects' || path === '/import')).toEqual(['/projects', '/import'])
  expect(await projectNames()).toEqual(['legacy-customers'])
})
