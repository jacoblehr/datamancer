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
