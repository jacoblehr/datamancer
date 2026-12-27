import { readFile, writeFile } from 'node:fs/promises'
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

type Backend = { port: number; token: string }
type Workflow = { id: string; version: number; recipePath: string; steps: { id: string; config: Record<string, unknown> }[] }

async function backendRequest<T>(backend: Backend, path: string): Promise<T> {
  const response = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
    headers: { Authorization: `Bearer ${backend.token}` },
  })
  expect(response.ok, `${response.status} ${path}`).toBe(true)
  return await response.json() as T
}

async function openSample(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample' }).first().click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
}

async function workflowPath(backend: Backend) {
  const workflows = await backendRequest<Workflow[]>(backend, '/workflows')
  return `/workflows/${workflows.find(({ steps }) => steps.length === 12)!.id}`
}

async function savedRecipe(backend: Backend, path: string) {
  const { steps, version, recipePath } = await backendRequest<Workflow>(backend, path)
  return { steps, version, recipePath, recipe: await readFile(recipePath, 'utf8') }
}

async function openPalette(page: Page, query: string) {
  await page.keyboard.press('Control+k')
  const search = page.getByRole('combobox', { name: 'Search workflows, datasets and actions' })
  await search.fill(query)
  return search
}

const draft = (page: Page) => page.getByRole('region', { name: 'New step draft' })
const plus = (page: Page) => page.getByRole('button', { name: 'Add step', exact: true }).first()
const confirm = (page: Page) => draft(page).getByRole('button', { name: 'Confirm step' })

test('Plus previews trim for the inspected column; Escape, close and tab exit leave the recipe untouched', async ({ page, backend }) => {
  await openSample(page)
  const path = await workflowPath(backend)
  const initial = await savedRecipe(backend, path)
  // Open a second workbench tab so the last draft can be abandoned by switching tabs.
  await openPalette(page, 'price-list.csv')
  await page.getByRole('dialog', { name: 'Command palette' }).getByRole('option', { name: /^price-list\.csv / }).click()
  const workflowTab = page.getByRole('tab', { name: 'Monthly orders (sample)', exact: true })
  await workflowTab.click()

  for (const leave of [
    async () => page.keyboard.press('Escape'),
    async () => draft(page).getByRole('button', { name: 'Close step draft' }).click(),
    async () => { await page.getByRole('tab', { name: 'price-list.csv', exact: true }).click(); await workflowTab.click() },
  ]) {
    await page.getByTitle('Inspect email', { exact: true }).click()
    await plus(page).click()
    await draft(page).getByRole('textbox', { name: 'Type a step' }).fill('trim')
    await expect(confirm(page)).toBeEnabled()
    await expect(draft(page).getByRole('checkbox', { name: 'email', exact: true })).toBeChecked()
    expect(await savedRecipe(backend, path)).toEqual(initial)
    await leave()
    await expect(draft(page)).toHaveCount(0)
    expect(await savedRecipe(backend, path)).toEqual(initial)
  }
})

test('Ctrl+K disambiguates, respects the explicitly named column, and confirms exactly one step at the cursor', async ({ page, backend }) => {
  await openSample(page)
  const path = await workflowPath(backend)
  const initial = await savedRecipe(backend, path)

  const ambiguous = await openPalette(page, 'trim')
  await expect(page.getByText(/Choose a step with the arrow keys/)).toBeVisible()
  await ambiguous.press('Enter')
  await expect(ambiguous).toBeVisible()
  await expect(draft(page)).toHaveCount(0)
  await page.getByRole('option', { name: /^Add step: Trim whitespace · email/ }).click()
  await expect(confirm(page)).toBeEnabled()
  await page.keyboard.press('Escape')
  expect(await savedRecipe(backend, path)).toEqual(initial)

  await openPalette(page, 'profile')
  await page.getByRole('option', { name: /^Show profile/ }).click()
  await expect(page.getByRole('tab', { name: 'Profile', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: 'Data', exact: true }).click()
  await expect(page.getByTitle('Inspect email', { exact: true })).toBeVisible()
  await openPalette(page, 'go to column amount')
  await page.getByRole('option', { name: /^Go to column amount/ }).click()
  const selected = await openPalette(page, 'trim')
  await expect(page.getByRole('option', { name: /^Add step: Trim whitespace · amount/ })).toBeVisible()
  await expect(page.getByRole('option', { name: /^Add step: Trim whitespace · email/ })).toHaveCount(0)
  await selected.fill('uppercase email')
  await selected.press('Enter')
  await expect(draft(page).getByText('New step · position 1')).toBeVisible()
  await expect(confirm(page)).toBeEnabled()
  expect(await savedRecipe(backend, path)).toEqual(initial)

  await confirm(page).click()
  await expect(draft(page)).toHaveCount(0)
  const saved = await savedRecipe(backend, path)
  expect(saved.version).toBe(initial.version + 1)
  expect(saved.steps.map(({ id }) => id).slice(1)).toEqual(initial.steps.map(({ id }) => id))
  expect(saved.steps[0]).toMatchObject({ position: 0, enabled: true, config: { op: 'uppercase', columns: ['email'] } })
  expect(saved.recipe).not.toBe(initial.recipe)
})

test('Plus requires a choice and a current preview even when the old response arrives late', async ({ page, backend }) => {
  await openSample(page)
  const path = await workflowPath(backend)
  const initial = await savedRecipe(backend, path)
  let releaseOld = () => {}
  let releaseNew = () => {}
  let oldStarted = () => {}
  let newStarted = () => {}
  const oldGate = new Promise<void>((resolve) => { releaseOld = resolve })
  const newGate = new Promise<void>((resolve) => { releaseNew = resolve })
  const oldRequest = new Promise<void>((resolve) => { oldStarted = resolve })
  const newRequest = new Promise<void>((resolve) => { newStarted = resolve })
  await page.exposeFunction('holdDraftPreview', (op: string) => {
    if (op === 'trim') { oldStarted(); return oldGate }
    newStarted(); return newGate
  })
  await page.evaluate(() => {
    const bridge = window as unknown as {
      __datamancerBackend: (method: string, path: string, body: unknown) => Promise<unknown>
      holdDraftPreview: (op: string) => Promise<void>
      releasedOldDraftPreview?: boolean
    }
    const invoke = bridge.__datamancerBackend
    bridge.__datamancerBackend = async (method, path, body) => {
      const result = await invoke(method, path, body)
      if (path === '/transform/preview') {
        const { spec } = body as { spec: { op: string } }
        await bridge.holdDraftPreview(spec.op)
        if (spec.op === 'trim') bridge.releasedOldDraftPreview = true
      }
      return result
    }
  })
  try {
    await plus(page).click()
    const query = draft(page).getByRole('textbox', { name: 'Type a step' })
    await query.fill('trim')
    await expect(draft(page).getByText('Choose the operation and column to preview.')).toBeVisible()
    await expect(confirm(page)).toHaveCount(0)
    await draft(page).getByRole('button', { name: /Trim.*email/ }).click()
    await oldRequest
    await query.fill('uppercase email')
    await newRequest
    releaseOld()
    await page.waitForFunction(() => (window as unknown as { releasedOldDraftPreview?: boolean }).releasedOldDraftPreview)
    await expect(confirm(page)).toBeDisabled()
    expect(await savedRecipe(backend, path)).toEqual(initial)
    releaseNew()
    await expect(confirm(page)).toBeEnabled()

    // A file editor can change the recipe without increasing its stored version.
    const editedRecipe = initial.recipe.replace(/^name: .+$/m, 'name: Edited outside the app')
    expect(editedRecipe).not.toBe(initial.recipe)
    await writeFile(initial.recipePath, editedRecipe, 'utf8')
    const changed = await savedRecipe(backend, path)
    expect(changed.version).toBe(initial.version)
    await confirm(page).click()
    await expect(page.getByText(/The recipe changed/)).toBeVisible()
    await expect(draft(page)).toHaveCount(0)
    expect(await savedRecipe(backend, path)).toEqual(changed)

    await plus(page).click()
    await expect(draft(page).getByText('New step · position 13')).toBeVisible()
    await draft(page).getByRole('textbox', { name: 'Type a step' }).fill('uppercase email')
    await expect(confirm(page)).toBeEnabled()
    await confirm(page).click()
    await expect(draft(page)).toHaveCount(0)
    const saved = await savedRecipe(backend, path)
    expect(saved.version).toBe(changed.version + 1)
    expect(saved.steps.at(-1)).toMatchObject({ position: 12, config: { op: 'uppercase', columns: ['email'] } })
  } finally {
    releaseOld()
    releaseNew()
  }
})
