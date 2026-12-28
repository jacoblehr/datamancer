/**
 * Playwright fixtures: a real backend per test and a stand-in for the Tauri
 * bridge, so the UI runs in a plain browser exactly as it does in the app.
 *
 * The Rust shell normally proxies `invoke_backend` with the launch token;
 * here a Node-side function does the same, so no CORS or token reaches the
 * page. Native dialogs and OS events can be simulated through the shim.
 */
import { test as base, type Page } from '@playwright/test'
import { execFileSync, spawn, type ChildProcessWithoutNullStreams } from 'node:child_process'
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../../..')

export interface Backend {
  port: number
  token: string
  dataDir: string
}

/** Installs the test-only flagship compare recipe without adding a gallery sample. */
export async function installCompareFixture(backend: Backend): Promise<{ projectId: string; workflowId: string }> {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const base = `http://127.0.0.1:${backend.port}`
  async function request<T>(path: string, body: unknown): Promise<T> {
    const response = await fetch(`${base}${path}`, { method: 'POST', headers, body: JSON.stringify(body) })
    if (!response.ok) throw new Error(`fixture request ${path} failed: ${response.status} ${await response.text()}`)
    return await response.json() as T
  }
  const project = await request<{ id: string }>('/projects', { name: 'Flagship customer compare (e2e)' })
  const legacy = await request<{ id: string }>('/import', { projectId: project.id, source: { type: 'file', filePath: join(repoRoot, 'src/ui/e2e/fixtures/legacy-customers.csv') } })
  const replacement = await request<{ id: string }>('/import', { projectId: project.id, source: { type: 'file', filePath: join(repoRoot, 'src/ui/e2e/fixtures/replacement-customers.csv') } })
  const workflow = await request<{ id: string }>('/workflows/import', { projectId: project.id, filePath: join(repoRoot, 'src/ui/e2e/fixtures/compare-customers.recipe.yaml') })
  const selected = await fetch(`${base}/workflows/${workflow.id}/inputs`, { method: 'PUT', headers, body: JSON.stringify({ inputs: { _primary: legacy.id, replacement: replacement.id } }) })
  if (!selected.ok) throw new Error(`fixture input selection failed: ${selected.status} ${await selected.text()}`)
  return { projectId: project.id, workflowId: workflow.id }
}

/**
 * A compare workflow that passes on `ledger`, the selected input, and fails a
 * check after comparing on `ledger-next`, which gained a column and a row.
 * The before-compare variant fails its row-count check even on `ledger`.
 */
export async function installFailedCompareFixture(backend: Backend, checkPosition: 'before' | 'after' = 'after'): Promise<void> {
  const name = `Failed check ${checkPosition} compare (e2e)`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  async function request<T>(method: string, path: string, body: unknown): Promise<T> {
    const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, { method, headers, body: JSON.stringify(body) })
    if (!response.ok) throw new Error(`fixture request ${path} failed: ${response.status} ${await response.text()}`)
    return await response.json() as T
  }
  const files = {
    'ledger.csv': 'id,amount,code\n1,10,7\n2,20,n/a\n',
    'ledger-next.csv': 'id,amount,code,channel\n1,10,7,web\n2,20,n/a,web\n3,30,pending,store\n',
    'ledger-new.csv': 'id,amount\n1,10\n2,20\n',
    'recipe.yaml': `version: workflow.v1
name: ${name}
inputs:
  - id: main
    name: ledger
    required: true
    columns:
      - {name: id, type: integer, required: true}
      - {name: amount, type: integer, required: true}
      - {name: code, type: string, required: true}
  - id: replacement
    name: new ledger
    required: true
    columns:
      - {name: id, type: integer, required: true}
      - {name: amount, type: integer, required: true}
steps:
  - {id: codes, name: Read codes as numbers, op: cast, column: code, params: {type: integer}}
${checkPosition === 'before' ? '  - {id: size, name: Expect at most one ledger row, op: assert, params: {check: row_count, max: 1}}\n' : ''}  - id: compare
    name: Compare ledgers
    op: compare
    params:
      input: replacement
      keys: [{expected: id, actual: id}]
      fields: [{expected: amount, actual: amount}]
      fail_on: [duplicate_key]
${checkPosition === 'after' ? '  - {id: size, name: Expect no findings, op: assert, params: {check: row_count, max: 0}}\n' : ''}`,
  }
  for (const [name, text] of Object.entries(files)) writeFileSync(join(backend.dataDir, name), text)
  const project = await request<{ id: string }>('POST', '/projects', { name })
  const load = async (name: string) => (await request<{ id: string }>('POST', '/import', { projectId: project.id, source: { type: 'file', filePath: join(backend.dataDir, name) } })).id
  const [first, , replacement] = [await load('ledger.csv'), await load('ledger-next.csv'), await load('ledger-new.csv')]
  const workflow = await request<{ id: string }>('POST', '/workflows/import', { projectId: project.id, filePath: join(backend.dataDir, 'recipe.yaml') })
  await request('PUT', `/workflows/${workflow.id}/inputs`, { inputs: { _primary: first, replacement } })
}

/** Installs the Step Lab replace-from-input lesson with both inputs selected. */
export async function installReplaceFromInputFixture(backend: Backend): Promise<{ projectId: string; workflowId: string }> {
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const base = `http://127.0.0.1:${backend.port}`
  async function request<T>(path: string, body: unknown): Promise<T> {
    const response = await fetch(`${base}${path}`, { method: 'POST', headers, body: JSON.stringify(body) })
    if (!response.ok) throw new Error(`fixture request ${path} failed: ${response.status} ${await response.text()}`)
    return await response.json() as T
  }
  const lab = join(repoRoot, 'examples/step-lab')
  const project = await request<{ id: string }>('/projects', { name: 'Reviewed product labels (e2e)' })
  const products = await request<{ id: string }>('/import', { projectId: project.id, source: { type: 'file', filePath: join(lab, 'products.csv') } })
  const approved = await request<{ id: string }>('/import', { projectId: project.id, source: { type: 'file', filePath: join(lab, 'approved.csv') } })
  const workflow = await request<{ id: string }>('/workflows/import', { projectId: project.id, filePath: join(lab, 'replace-from-input.recipe.yaml') })
  const selected = await fetch(`${base}/workflows/${workflow.id}/inputs`, { method: 'PUT', headers, body: JSON.stringify({ inputs: { _primary: products.id, approved: approved.id } }) })
  if (!selected.ok) throw new Error(`fixture input selection failed: ${selected.status} ${await selected.text()}`)
  return { projectId: project.id, workflowId: workflow.id }
}

let binary: string | null = null

/** Builds the backend once per Playwright worker. */
function backendBinary(): string {
  if (binary) return binary
  const dir = mkdtempSync(join(tmpdir(), 'datamancer-e2e-bin-'))
  process.once('exit', () => rmSync(dir, { recursive: true, force: true }))
  const out = join(dir, process.platform === 'win32' ? 'datamancer-backend.exe' : 'datamancer-backend')
  execFileSync('go', ['build', '-o', out, './src/backend'], { cwd: repoRoot, stdio: 'inherit' })
  binary = out
  return out
}

function startBackend(): Promise<{ backend: Backend; child: ChildProcessWithoutNullStreams }> {
  const dataDir = mkdtempSync(join(tmpdir(), 'datamancer-e2e-data-'))
  // Projects go under the temporary data directory, never the real ~/Datamancer.
  const child = spawn(backendBinary(), ['serve'], { env: { ...process.env, DATAMANCER_DATA_DIR: dataDir, DATAMANCER_PROJECTS_DIR: join(dataDir, 'projects') } })
  return new Promise((resolvePromise, reject) => {
    let out = ''
    let token = ''
    const timer = setTimeout(() => reject(new Error(`backend did not start:\n${out}`)), 30_000)
    child.stderr.on('data', (chunk: Buffer) => { if (process.env.E2E_BACKEND_LOGS) process.stderr.write(chunk) })
    child.stdout.on('data', (chunk: Buffer) => {
      out += chunk.toString()
      token ||= /TOKEN=([0-9a-f]+)/.exec(out)?.[1] ?? ''
      const port = /PORT=(\d+)/.exec(out)?.[1]
      if (token && port) {
        clearTimeout(timer)
        resolvePromise({ backend: { port: Number(port), token, dataDir }, child })
      }
    })
    child.on('exit', (code) => { clearTimeout(timer); reject(new Error(`backend exited (${code}):\n${out}`)) })
  })
}

/** Installs the Tauri bridge stand-in before any app script runs. */
async function installTauriShim(page: Page, backend: Backend) {
  await page.exposeFunction('__datamancerBackend', async (method: string, path: string, body: unknown, timeoutMs?: number) => {
    if (process.env.E2E_TRACE) console.log('->', method, path)
    const res = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
      method,
      signal: timeoutMs === undefined ? undefined : AbortSignal.timeout(timeoutMs),
      headers: { Authorization: `Bearer ${backend.token}`, ...(body != null && method !== 'GET' ? { 'Content-Type': 'application/json' } : {}) },
      body: body != null && method !== 'GET' ? JSON.stringify(body) : undefined,
    })
    if (process.env.E2E_TRACE) console.log('<-', res.status, method, path)
    if (res.status === 204) return { ok: true, value: null }
    const text = await res.text()
    let json: unknown = null
    try { json = text ? JSON.parse(text) : null } catch { /* reported below */ }
    if (!res.ok) {
      // Same shape as the Rust proxy's BackendError.
      const message = (json as { error?: string } | null)?.error ?? (text.trim() || `backend error (HTTP ${res.status})`)
      return { ok: false, value: { status: res.status, message } }
    }
    return { ok: true, value: json }
  })
  await page.addInitScript(({ port, token }) => {
    let callbackId = 0
    let listenerId = 0
    const listeners = new Map<number, { event: string; handler: number }>()
    // SAFETY: the shim adds untyped globals (Tauri internals, callbacks and the
    // exposed backend function) that the app reads by name.
    const w = window as unknown as Record<string, unknown>
    w.isTauri = true
    w.__emitTauriEvent = (event: string, payload: unknown) => {
      for (const [id, subscription] of listeners) {
        if (subscription.event !== event) continue
        const callback = w[`_${subscription.handler}`] as (value: unknown) => void
        callback({ event, payload, id })
      }
    }
    w.__TAURI_EVENT_PLUGIN_INTERNALS__ = {
      unregisterListener(_event: string, id: number) {
        const subscription = listeners.get(id)
        if (subscription) delete w[`_${subscription.handler}`]
        listeners.delete(id)
      },
    }
    w.__TAURI_INTERNALS__ = {
      metadata: { currentWindow: { label: 'main' }, currentWebview: { label: 'main', windowLabel: 'main' } },
      transformCallback(callback: (value: unknown) => void) {
        const id = ++callbackId
        w[`_${id}`] = callback
        return id
      },
      async invoke(cmd: string, args: Record<string, unknown> = {}) {
        if (cmd === 'invoke_backend') {
          const call = w.__datamancerBackend as (m: unknown, p: unknown, b: unknown, timeout: unknown) => Promise<{ ok: boolean; value: unknown }>
          const result = await call(args.method, args.path, args.body, args.timeoutMs)
          if (!result.ok) throw result.value
          return result.value
        }
        if (cmd === 'get_backend_connection') return { port, token }
        if (cmd === 'plugin:event|listen') {
          const id = ++listenerId
          listeners.set(id, { event: String(args.event), handler: Number(args.handler) })
          return id
        }
        if (cmd === 'plugin:event|unlisten') return
        if (cmd.startsWith('plugin:notification|')) return cmd.endsWith('is_permission_granted') ? false : 'denied'
        throw new Error(`e2e: Tauri command ${cmd} is not available in the browser`)
      },
    }
  }, { port: backend.port, token: backend.token })
}

export const test = base.extend<{ backend: Backend }>({
  backend: async ({ page }, use) => {
    const { backend, child } = await startBackend()
    try {
      await installTauriShim(page, backend)
      await use(backend)
    } finally {
      // Node's stdio can use sockets, not the named pipe the Rust shell uses.
      // Ask the backend to shut down explicitly instead of waiting for EOF.
      if (child.exitCode === null && child.signalCode === null) {
        const exited = new Promise((r) => child.once('exit', r))
        child.kill('SIGTERM')
        const killer = setTimeout(() => child.kill('SIGKILL'), 15_000)
        await exited
        clearTimeout(killer)
      }
      rmSync(backend.dataDir, { recursive: true, force: true })
    }
  },
})

export { expect } from '@playwright/test'
