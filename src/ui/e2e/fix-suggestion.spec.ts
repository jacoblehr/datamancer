import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect, test } from './fixtures'

const duplicates = resolve(dirname(fileURLToPath(import.meta.url)), '../../../examples/sample-reconciliation/statement-duplicate.csv')

// A failed check gets an explanation and a proposed step, and the step is
// added in front of the failed one only when the user chooses it.
test('suggest a fix: duplicate statement IDs fail the check, dedup is proposed', async ({ page, backend }) => {
  await page.goto('/')
  await page.getByRole('button', { name: /statement reconciliation/i }).first().click()
  await expect(page.getByText('Statement reconciliation (sample)').first()).toBeVisible()
  await page.screenshot({ path: 'test-results/fix-0-opened.png' })

  // The duplicate fixture is not installed by the gallery and a browser has no
  // file dialog, so import it through the backend as the desktop would.
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const base = `http://127.0.0.1:${backend.port}`
  const projects = (await (await fetch(`${base}/projects`, { headers })).json()) as { id: string }[]
  const imported = await fetch(`${base}/import`, { method: 'POST', headers, body: JSON.stringify({ projectId: projects[0].id, source: { type: 'file', filePath: duplicates } }) })
  expect(imported.ok).toBe(true)
  await page.reload()
  await page.getByRole('button', { name: 'Open Statement reconciliation' }).first().click()

  // Select the duplicate file as the primary input and run: the uniqueness check fails.
  const input = page.locator('select').filter({ has: page.locator('option', { hasText: 'statement-duplicate.csv' }) }).first()
  await input.selectOption({ label: (await input.locator('option', { hasText: 'statement-duplicate.csv' }).textContent()) ?? '' })
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await page.getByRole('button', { name: 'Runs' }).click()
  await expect(page.getByText(/^Check failed:/).first()).toBeVisible()
  await page.screenshot({ path: 'test-results/fix-2-failed.png' })

  // Explain it, from what the run recorded.
  await page.getByRole('button', { name: 'Suggest a fix' }).first().click()
  const fixes = page.getByLabel('Suggested fixes')
  await expect(fixes.getByText(/uniqueness check on transaction_id failed/)).toBeVisible()
  await expect(fixes.getByText('Remove duplicates before the check')).toBeVisible()
  await page.screenshot({ path: 'test-results/fix-3-suggestions.png' })

  // Adding the step is the user's choice: it is previewed on the failed step's input, then applied from the preview.
  await fixes.getByRole('button', { name: 'Add this step before the failed step' }).click()
  const preview = page.getByRole('dialog', { name: 'Remove duplicates before the check' })
  await expect(preview.getByText(/rows will change\./)).toBeVisible({ timeout: 30_000 })
  await expect(preview.getByText('No changes have been applied.')).toBeVisible()
  await preview.getByRole('button', { name: 'Apply step' }).click()
  await expect(page.getByText(/^Added "Remove duplicates by transaction_id"/)).toBeVisible()
  await expect(page.getByText('7 steps').first()).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })
  await page.screenshot({ path: 'test-results/fix-4-fixed.png' })
})
