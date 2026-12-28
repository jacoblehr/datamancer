import { mkdirSync, renameSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, installCompareFixture, test } from './fixtures'

// A paused inbox does not get job events. Its poll must mark a previously
// readable status stale when the folder disappears and clear it on recovery.
test('inbox polling distinguishes stale status from idle', async ({ page, backend }) => {
  const { workflowId } = await installCompareFixture(backend)
  const inbox = join(backend.dataDir, 'inbox')
  const moved = join(backend.dataDir, 'moved-inbox')
  mkdirSync(inbox)
  writeFileSync(join(inbox, 'waiting.csv'), 'name\nAda\n')
  const path = `/workflows/${workflowId}/automation`
  const saved = await fetch(`http://127.0.0.1:${backend.port}${path}`, {
    method: 'PUT',
    headers: { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' },
    body: JSON.stringify({ enabled: false, folder: inbox, runExisting: true }),
  })
  expect(saved.status).toBe(200)

  await page.clock.install()
  await page.goto('/')
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Automate', exact: true }).click()
  const pending = page.getByText('1 file(s) waiting')
  const stale = page.getByRole('alert').filter({ hasText: 'Inbox status is stale' })
  await expect(pending).toBeVisible()

  renameSync(inbox, moved)
  await page.clock.fastForward(12_000)
  await expect(stale).toContainText('Cannot read the inbox folder')
  await expect(pending).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Run now' })).toBeDisabled()
  // A subsequent failure must not clear the alert or replace the draft.
  const folderInput = page.getByRole('textbox', { name: 'Inbox folder' })
  await folderInput.fill(`${inbox}-draft`)
  await page.clock.fastForward(12_000)
  await expect(stale).toBeVisible()
  await expect(folderInput).toHaveValue(`${inbox}-draft`)

  // Reopening the panel while the folder is gone keeps the saved settings, so
  // the inbox can still be repaired, paused or removed.
  await page.reload()
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Automate', exact: true }).click()
  await expect(page.getByRole('alert').filter({ hasText: 'Inbox status is unavailable' })).toBeVisible()
  await expect(folderInput).toHaveValue(inbox)
  await expect(page.getByRole('button', { name: 'Remove' })).toBeEnabled()
  await expect(pending).toHaveCount(0)
  await folderInput.fill(`${inbox}-draft`)

  renameSync(moved, inbox)
  await page.clock.fastForward(12_000)
  await expect(stale).toHaveCount(0)
  await expect(pending).toBeVisible()
  await expect(folderInput).toHaveValue(`${inbox}-draft`)
})

// The status request itself fails, first before any settings were read and then
// after. The bridge is wrapped in the page to inject that failure.
test('a failed status request keeps saved settings and focus', async ({ page, backend }) => {
  const { workflowId } = await installCompareFixture(backend)
  const inbox = join(backend.dataDir, 'inbox')
  mkdirSync(inbox)
  const path = `/workflows/${workflowId}/automation`
  const api = `http://127.0.0.1:${backend.port}${path}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const settings = { enabled: false, folder: inbox, pattern: 'saved-*.csv', failOnDrift: false }
  expect((await fetch(api, { method: 'PUT', headers, body: JSON.stringify(settings) })).status).toBe(200)

  await page.clock.install()
  await page.goto('/')
  await page.evaluate(() => {
    // SAFETY: the Tauri shim exposes this function; the flag is test-only.
    const w = window as unknown as { failStatus: boolean; __datamancerBackend: (...args: unknown[]) => Promise<unknown> }
    const send = w.__datamancerBackend
    w.failStatus = true
    w.__datamancerBackend = (...args) => w.failStatus && args[0] === 'GET' && String(args[1]).endsWith('/automation')
      ? Promise.resolve({ ok: false, value: { status: 0, message: 'Backend request failed: http://127.0.0.1:1/x' } })
      : send(...args)
  })
  const fail = (value: boolean) => page.evaluate((v) => { Object.assign(window, { failStatus: v }) }, value)
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Automate', exact: true }).click()

  const alert = page.getByRole('alert')
  const folderInput = page.getByRole('textbox', { name: 'Inbox folder' })
  await expect(alert).toContainText('Inbox status is unavailable. Couldn’t reach Datamancer. Trying again automatically.')
  await expect(alert).not.toContainText('127.0.0.1')
  await expect(alert.getByRole('button', { name: 'Copy details' })).toBeVisible()
  await expect(page.getByText('Last known')).toHaveCount(0)
  await expect(folderInput).toBeDisabled()
  await expect(page.getByRole('button', { name: 'Start watching' })).toBeDisabled()

  await fail(false)
  await page.clock.fastForward(12_000)
  await expect(alert).toHaveCount(0)
  await expect(folderInput).toHaveValue(inbox)
  await expect(page.getByRole('textbox', { name: 'Files to pick up' })).toHaveValue('saved-*.csv')
  await expect(page.getByRole('checkbox', { name: /^Paused/ })).toBeChecked()
  await expect(page.getByRole('button', { name: 'Save' })).toBeEnabled()

  const run = page.getByRole('button', { name: 'Run now' })
  await run.focus()
  await fail(true)
  await page.clock.fastForward(12_000)
  await expect(alert).toContainText('Inbox status is stale. Couldn’t reach Datamancer.')
  await expect(run).toHaveAttribute('aria-disabled', 'true')
  await expect(run).toBeFocused()
  await page.evaluate(() => {
    const w = window as unknown as { runCalls: number; __datamancerBackend: (...args: unknown[]) => Promise<unknown> }
    const send = w.__datamancerBackend
    w.runCalls = 0
    w.__datamancerBackend = (...args) => {
      if (args[0] === 'POST') w.runCalls++
      return send(...args)
    }
  })
  await page.keyboard.press('Enter')
  expect(await page.evaluate(() => (window as unknown as { runCalls: number }).runCalls)).toBe(0)

  await fail(false)
  await page.clock.fastForward(12_000)
  await expect(run).toHaveAttribute('aria-disabled', 'false')
  await expect(run).toBeFocused()
})
