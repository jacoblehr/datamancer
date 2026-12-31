import { writeFile } from 'node:fs/promises'
import { join, resolve } from 'node:path'
import { expect, installReplaceFromInputFixture, test } from './fixtures'

// Regenerates the README screenshots in docs/screenshots:
//   UPDATE_SCREENSHOTS=1 npm run e2e --workspace=src/ui -- screenshots
const docs = (name: string) => resolve(import.meta.dirname, '../../../docs/screenshots', name)

test.skip(!process.env.UPDATE_SCREENSHOTS, 'set UPDATE_SCREENSHOTS=1 to regenerate docs/screenshots')

test('README screenshots', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Samples' })).toBeVisible()
  await expect(page.getByText('Statement reconciliation')).toBeVisible()
  await page.screenshot({ path: docs('sample-gallery.png') })

  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
  // Wait for the data view to settle on the result, not the run bar alone.
  await expect(page.getByRole('button', { name: 'Result', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByText(/^Rows 1-30 of 30/)).toBeVisible()
  await expect(page.getByText('Updating…')).toHaveCount(0)
  await page.screenshot({ path: docs('workflow.png') })

  await page.getByRole('button', { name: 'Automate' }).click()
  await page.getByPlaceholder('/path/to/inbox').first().fill('/tmp/datamancer-demo/inbox')
  await page.screenshot({ path: docs('automation.png') })
})

test('README profile and step preview', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await expect(page.getByRole('combobox', { name: 'Sort columns' })).toBeVisible()
  await page.getByRole('button', { name: /^email .*uniq/ }).click()
  await expect(page.getByRole('heading', { name: 'Distribution' })).toBeVisible()
  await expect(page.locator('button.stream-card')).toHaveCount(9)
  await expect(page.locator('.skeleton')).toHaveCount(0)
  await page.screenshot({ path: docs('profile.png'), animations: 'disabled' })

  await page.getByRole('button', { name: /^1 Trim whitespace/ }).click()
  // The preview follows the step's settings; a saved step shows its own operation.
  await expect(page.getByRole('status').filter({ hasText: 'Preview up to date' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Change operation…' })).toBeVisible()
  await page.screenshot({ path: docs('step-preview.png'), animations: 'disabled' })
})

test('README comparison finding', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: /migration rehearsal/i }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo')).toContainText('Verified with blockers')
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Verified with blockers' })).toBeVisible()
  const finding = page.getByRole('row').filter({ hasText: 'balance' }).first()
  await expect(finding).toContainText('250')
  await expect(finding).toContainText('275')
  await expect(finding).toContainText('Different')
  await expect(page.getByRole('row').filter({ hasText: 'Unexpected' })).toContainText('C-004')
  await page.screenshot({ path: docs('compare-finding.png'), animations: 'disabled' })
})

test('README contextual comparison setup', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await page.getByRole('button', { name: 'Compare with…', exact: true }).click()
  const setup = page.getByRole('dialog', { name: 'Compare two exports' })
  const datasets = setup.getByLabel('Replacement dataset')
  const replacement = await datasets.getByRole('option', { name: /orders-2025-02/ }).getAttribute('value')
  await datasets.selectOption(replacement!)
  await setup.getByRole('button', { name: 'Review keys and fields' }).click()
  await setup.getByLabel('Legacy key 1').selectOption('order_id')
  await setup.getByLabel('Replacement key 1').selectOption('order_id')
  await expect(setup.getByRole('button', { name: 'Open comparison' })).toBeEnabled()
  await page.screenshot({ path: docs('compare-setup.png'), animations: 'disabled' })
})

test('README replace from input', async ({ page, backend }) => {
  await installReplaceFromInputFixture(backend)
  await page.goto('/')
  const name = 'Reviewed product labels (e2e)'
  await page.getByText(name, { exact: true }).click()
  await page.getByRole('button', { name: 'Apply reviewed product labels by SKU', exact: true }).click()
  await page.getByRole('button', { name: /^1 Apply only the reviewed labels/ }).click()
  await expect(page.getByRole('heading', { name: 'Replace from input' })).toBeVisible()
  await page.getByRole('button', { name: 'Preview replacement', exact: true }).click()
  await expect(page.getByText('1 row would change across the full snapshot.')).toBeVisible()
  await expect(page.getByText('Short bolt')).toBeVisible()
  await page.screenshot({ path: docs('replace-from-input.png'), animations: 'disabled' })
})

test('README preparation flow', async ({ page, backend }) => {
  // Native file dialogs are stood in for by paths set on the page.
  await page.addInitScript(() => {
    const w = window as unknown as {
      __openPath?: string
      __savePath?: string
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> }
    }
    const invoke = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = async (cmd, args) => {
      if (cmd === 'plugin:dialog|open') return w.__openPath ?? null
      if (cmd === 'plugin:dialog|save') return w.__savePath ?? null
      return invoke(cmd, args)
    }
  })
  const next = join(backend.dataDir, 'customers-may.csv')
  await writeFile(next, 'customer_id,name,email,plan,region\n 00131 ,Barbara Liskov,liskov@example.test,pro,north\n00132,John Example,john@example.test,basic,south\n')
  const padded = join(backend.dataDir, 'customers-june.csv')
  await writeFile(padded, 'customer_id,name,email,plan,signup_date\n00124,Alan Example,alan@example.test,basic,2025-01-15\n 00124 ,Alan Example,alan.new@example.test,basic,2025-06-01\n')
  // Toasts would cover the run panel, so they are dismissed first.
  const shot = async (name: string) => {
    const toasts = page.getByRole('button', { name: 'Dismiss notification' })
    await expect(async () => {
      if (await toasts.count()) await toasts.first().click({ timeout: 1_000 })
      await expect(toasts).toHaveCount(0, { timeout: 100 })
    }).toPass()
    await page.screenshot({ path: docs(name), animations: 'disabled' })
  }

  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample', exact: true }).click()
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  // The README's order: profile, validate, then repair.
  const whitespace = page.getByRole('button', { name: /^View affected rows: .* in "customer_id" have leading\/trailing whitespace$/ })
  await expect(page.getByRole('button', { name: /^Review fix: .*[Tt]rim/ }).first()).toBeVisible()
  await page.getByRole('button', { name: /^Review fix: .*[Tt]rim/ }).first().evaluate((el) => el.scrollIntoView({ block: 'end' }))
  await shot('profile-issues.png')
  await whitespace.click()
  await expect(page.getByRole('heading', { name: /^Affected rows:/ })).toBeFocused()
  await expect(page.getByRole('cell', { name: /00124/ })).toBeVisible()
  await shot('affected-rows.png')
  await page.getByRole('button', { name: 'Back to profile' }).click()

  await page.getByRole('button', { name: /^Review fix: .*[Tt]rim/ }).first().click()
  const preview = page.getByRole('dialog')
  await expect(preview.getByText('3 of 12 rows will change.')).toBeVisible()
  await expect(preview.getByRole('table')).toBeVisible()
  await shot('fix-preview.png')
  await preview.getByRole('button', { name: 'Cancel' }).click()

  await page.getByRole('button', { name: 'New workflow from this data' }).click()
  await page.getByRole('button', { name: 'Add step', exact: true }).first().click()
  const draft = page.getByRole('region', { name: 'New step draft' })
  await draft.getByRole('button', { name: 'Checks', exact: true }).click()
  await draft.locator('select').first().selectOption('unique')
  await draft.getByRole('checkbox', { name: 'customer_id' }).check()
  // The ID alone also catches the two different people who have none.
  await expect(draft.getByText(/This rule fails on 4 rows now/)).toBeVisible()
  await draft.getByRole('checkbox', { name: 'name' }).check()
  await expect(draft.getByText(/This rule fails on 2 rows now/)).toBeVisible()
  await draft.getByRole('button', { name: 'Add rule' }).click()
  await expect(page.locator('[data-step-row]')).toHaveCount(1)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await page.getByRole('button', { name: 'Details', exact: true }).click()
  await expect(page.getByText('Rejected candidate. Not published.').first()).toBeVisible()
  await page.getByRole('button', { name: 'Suggest a fix' }).first().click()
  const addFix = page.getByRole('button', { name: 'Add this step before the failed step' })
  await expect(addFix).toBeVisible()
  await addFix.scrollIntoViewIfNeeded()
  await shot('check-failed.png')

  await addFix.click()
  const repair = page.getByRole('dialog')
  await expect(repair.getByText('1 of 12 rows will be removed.')).toBeVisible()
  await repair.getByRole('button', { name: 'Apply step' }).click()
  await expect(page.locator('[data-step-row]')).toHaveCount(2)
  await page.getByRole('tab', { name: 'Profile', exact: true }).click()
  await page.getByRole('button', { name: /^Review fix: .*[Tt]rim/ }).first().click()
  const trim = page.getByRole('dialog')
  await expect(trim.getByText(/rows will change\./)).toBeVisible()
  await trim.getByRole('button', { name: 'Apply step' }).click()
  await expect(page.locator('[data-step-row]')).toHaveCount(3)
  // A check sees only the steps above it, so the README has Trim moved above the uniqueness check.
  const steps = page.locator('[data-step-row]')
  await steps.nth(2).click()
  await page.getByRole('button', { name: 'Move step up' }).click()
  await expect(steps.nth(0)).toContainText('Remove duplicates by customer_id, name')
  await expect(steps.nth(1)).toContainText('Trim whitespace')
  await expect(steps.nth(2)).toContainText('Check customer_id, name are unique')
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  const output = page.getByTestId('publish-output').first()
  await expect(output).toContainText('Ready to publish')
  await page.evaluate((path) => { (window as unknown as { __savePath: string }).__savePath = path }, test.info().outputPath('customers-clean.csv')) // not in the private data folder
  await output.getByRole('button', { name: 'Publish output' }).click()
  await expect(output).toContainText('to customers-clean.csv')
  await shot('publish.png')

  await page.evaluate((path) => { (window as unknown as { __openPath: string }).__openPath = path }, next)
  await page.getByTestId('next-file').click()
  await page.getByRole('button', { name: 'Import snapshot' }).click()
  await expect(page.getByText('customers-may.csv is selected. Not run yet.').first()).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('button', { name: /1 left out/ })).toBeVisible()
  await expect(output).toContainText('Ready to publish')
  await shot('new-file.png')

  // The same customer twice, once with a padded ID, must not get past the check.
  await page.evaluate((path) => { (window as unknown as { __openPath: string }).__openPath = path }, padded)
  await page.getByTestId('next-file').click()
  await page.getByRole('button', { name: 'Import snapshot' }).click()
  await expect(page.getByText('customers-june.csv is selected. Not run yet.').first()).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(output).toContainText('Rejected candidate. Not published.')
})
