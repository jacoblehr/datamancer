import { readFileSync } from 'node:fs'
import type { Locator, Page } from '@playwright/test'
import { expect, installCompareFixture, installFailedCompareFixture, test } from './fixtures'

/** Compare's one result summary is headed by the verdict. */
const verdictHeading = (page: Page) => page.getByRole('heading', { name: /^(Verified with blockers|Passed declared checks|Could not verify)$/ })

/** The compare fixture is test-only: it exercises the flagship legacy/replacement pair without adding a gallery sample. */
test('compare investigation: a changed mapping does not prove resolution', async ({ page, backend }) => {
  await page.goto('/')
  await installCompareFixture(backend)
  await page.reload()
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()

  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })

  // The bottom run bar opens the persisted compare run without changing the selected step.
  await expect(page.getByRole('button', { name: 'Open findings' })).toHaveCount(2)
  await page.getByRole('button', { name: 'Open findings' }).nth(1).click()
  await expect(verdictHeading(page)).toBeFocused()
  // Compare says the result itself: no run bar or step link repeats it.
  await expect(page.getByRole('contentinfo')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Open findings' })).toHaveCount(0)
  await expect(page.getByText('Passed declared checks')).toHaveCount(1)

  // The compare-step badge is an equivalent entry point with the same run/step context.
  await page.getByRole('tab', { name: 'Data', exact: true }).click()
  await page.getByRole('button', { name: 'Open findings' }).first().click()
  await expect(verdictHeading(page)).toBeFocused()

  // The runs inspector exposes the same eligible historical run action.
  await page.getByRole('button', { name: 'Runs' }).click()
  await expect(page.getByRole('heading', { name: 'History' })).toBeVisible()
  await page.getByRole('button', { name: 'Open findings' }).last().click()
  await expect(verdictHeading(page)).toBeVisible()

  await page.getByRole('button', { name: /Compare replacement customers/ }).click()
  await expect(verdictHeading(page)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Different' })).toBeVisible()
  await page.getByRole('row').filter({ hasText: 'balance' }).first().click()
  const sourceDrawer = page.getByRole('dialog', { name: 'Original source rows' })
  await expect(page.getByText('Original source rows')).toBeVisible()
  await expect(sourceDrawer).toContainText('12500')
  await expect(sourceDrawer).toContainText('150.00')
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first().getByText('Different', { exact: true })).toBeVisible()
  await expect(page.getByText('Source rows could not be loaded', { exact: true })).toHaveCount(0)

  await page.getByRole('button', { name: 'Edit field mapping' }).click()
  await expect(page.getByText('Compare inputs')).toBeVisible()
  await page.getByLabel('Actual expression').nth(1).fill('balance - 25')
  await page.getByRole('button', { name: 'Save step' }).click()
  // The editor holds unsaved changes until the save returns; leaving before that is refused.
  await expect(page.getByText('Saving…')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await page.getByRole('contentinfo').getByRole('button', { name: 'Open findings' }).click()
  await expect(verdictHeading(page)).toBeVisible()
  await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
  await expect(page.getByText('No findings for this run')).toBeVisible({ timeout: 30_000 })
  await expect(page.getByText('Not found under the current rules; resolution not verified')).toBeVisible()

  // An unrelated global rerun must not inherit the old finding origin or steal focus.
  const runAgain = page.getByRole('button', { name: 'Run', exact: true })
  await runAgain.click()
  await expect(page.getByText('No findings for this run')).toBeVisible({ timeout: 30_000 })
  await expect(runAgain).toBeFocused()
  await expect(page.getByText('Cleared', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Still present', { exact: true })).toHaveCount(0)
  await expect(page.getByText('Changed', { exact: true })).toHaveCount(0)

  // History must reopen the original immutable run, and step navigation must keep it selected.
  const history = page.getByRole('heading', { name: 'History' })
  if (!(await history.isVisible())) await page.getByRole('button', { name: 'Runs', exact: true }).click()
  await expect(history).toBeVisible()
  await page.locator('section[aria-labelledby="run-history"]').getByRole('button', { name: 'Open findings' }).last().click()
  await expect(verdictHeading(page)).toBeVisible()
  await page.getByRole('button', { name: /Compare replacement customers/ }).click()
  await expect(verdictHeading(page)).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first()).toContainText('125')
  await expect(page.getByRole('row').filter({ hasText: 'balance' }).first()).toContainText('150')
  await expect(page.getByText('No earlier comparison to compare against')).toBeVisible()
  await expect(page.getByText('Cleared', { exact: true })).toHaveCount(0)
})

test('a default-gated comparison leaves Data selected and can be opened, inspected, and shared', async ({ page, backend: _backend }, info) => {
  const reportPath = info.outputPath('readiness.html')
  const findingsPath = info.outputPath('findings.csv')
  await page.goto('/')
  await page.getByRole('button', { name: /migration rehearsal/i }).click()
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  const runBar = page.getByRole('contentinfo')
  await expect(runBar).toContainText('Verified with blockers')
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  await expect(page.getByText('Verified with blockers')).toHaveCount(1)
  // The header control survives the result update and keeps focus.
  const runLabel = page.getByRole('region', { name: 'Verified with blockers' }).locator('[title^="Run "]')
  const previousRun = (await runLabel.getAttribute('title')) ?? ''
  expect(previousRun).toMatch(/^Run \S+$/)
  const headerRun = page.getByRole('button', { name: 'Run', exact: true })
  await headerRun.click()
  await expect(runLabel).not.toHaveAttribute('title', previousRun)
  await expect(runLabel).toHaveAttribute('title', /^Run \S+$/)
  await expect(headerRun).toBeFocused()
  await page.getByRole('button', { name: /open finding: balance/i }).click()
  const drawer = page.getByRole('dialog', { name: 'Original source rows' })
  await expect(drawer).toContainText('25000')
  await expect(drawer).toContainText('275.00')
  await expect(drawer).toContainText('Recorded comparison rule')
  const rule = drawer.getByRole('region', { name: 'Recorded comparison rule' })
  await expect(rule).toContainText('Exact comparison · Different')
  await expect(rule).not.toContainText(/250|275|DOUBLE|DECIMAL/)
  const compared = drawer.getByRole('table', { name: 'Compared values' })
  await expect(compared).toContainText('250.0')
  await expect(compared).toContainText('275.00')
  await page.keyboard.press('Escape')
  await page.evaluate(({ reportPath, findingsPath }) => {
    const internals = (window as unknown as { __TAURI_INTERNALS__: { invoke: (command: string, args?: unknown) => Promise<unknown> } }).__TAURI_INTERNALS__
    const invoke = internals.invoke.bind(internals)
    let saves = 0
    internals.invoke = (command, args) => command === 'plugin:dialog|save' ? Promise.resolve(++saves === 1 ? reportPath : findingsPath) : invoke(command, args)
  }, { reportPath, findingsPath })
  await page.getByRole('button', { name: 'Save readiness report' }).click()
  await expect(page.getByText('Saved shareable readiness report')).toBeVisible()
  const report = readFileSync(reportPath, 'utf8')
  expect(report).toContain('Verified with blockers')
  expect(report).not.toContain('C-002')
  expect(report).not.toContain('275.00')
  await page.getByRole('button', { name: 'Export findings' }).click()
  await expect(page.getByText('Exported findings to findings.csv')).toBeVisible()
  expect(readFileSync(findingsPath, 'utf8')).toContain('C-002')
  await page.getByRole('tab', { name: 'Data', exact: true }).click()
  await page.getByRole('button', { name: 'Runs', exact: true }).click()
  await page.locator('section[aria-labelledby="run-history"]').getByRole('button', { name: 'Open findings' }).first().click()
  await expect(page.getByRole('tab', { name: 'Compare', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
  await expect(page.getByText('Count change from previous run:', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: /open finding: balance/i }).click()
  await expect(drawer).toContainText('Persistent vs. previous comparison')
})

test('reopening the tab of a blocked run keeps its comparison', async ({ page, backend: _backend }) => {
  await page.goto('/')
  await page.getByRole('button', { name: /migration rehearsal/i }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo')).toContainText('Verified with blockers')

  const compare = page.getByRole('tab', { name: 'Compare', exact: true })
  await expect(compare).toBeVisible()
  await page.keyboard.press('Control+w')
  await expect(compare).toHaveCount(0)
  await page.getByRole('button', { name: 'Compare legacy and replacement customers (sample)', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await compare.click()
  await expect(verdictHeading(page)).toHaveText('Verified with blockers')
  await expect(page.getByRole('row').filter({ hasText: 'Unexpected' })).toContainText('C-004')
})

test('a reopened tab does not show an older pass in place of a newer blocked run', async ({ page, backend }) => {
  await page.goto('/')
  const { workflowId } = await installCompareFixture(backend)
  await page.reload()
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  const workflow = page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true })
  await workflow.click()
  const run = page.getByRole('button', { name: 'Run', exact: true })
  const runBar = page.getByRole('contentinfo')
  await run.click()
  await expect(runBar).toContainText('Succeeded')

  // Tighten the gate so that the next run of the same inputs is blocked.
  const url = `http://127.0.0.1:${backend.port}/workflows/${workflowId}`
  const headers = { Authorization: `Bearer ${backend.token}`, 'Content-Type': 'application/json' }
  const recipe = await (await fetch(url, { headers })).json() as { steps: { id: string; config: Record<string, unknown> }[] }
  const step = recipe.steps.find((candidate) => candidate.config.op === 'compare')!
  const updated = await fetch(`${url}/steps/${step.id}`, { method: 'PUT', headers, body: JSON.stringify({ config: { ...step.config, params: { ...step.config.params as object, fail_on: ['value_discrepancy'] } } }) })
  expect(updated.ok).toBe(true)
  await run.click()
  await expect(runBar).toContainText('Verified with blockers')

  const compare = page.getByRole('tab', { name: 'Compare', exact: true })
  await page.keyboard.press('Control+w')
  await expect(compare).toHaveCount(0)
  await workflow.click()
  await expect(run).toBeEnabled()

  // The inspector and the step list, before Compare has selected any run.
  const runs = page.getByRole('button', { name: 'Runs', exact: true })
  await runs.click()
  await expect(page.locator('section[aria-labelledby="latest-run"]')).toContainText('found blockers')
  await runs.click()
  await expect(page.getByRole('heading', { name: 'History' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Open findings' }).click()
  await expect(verdictHeading(page)).toHaveText('Verified with blockers')
  await expect(page.getByRole('region', { name: 'Verified with blockers' })).toContainText('legacy rows')
})

test('an existing data view can start a separate comparison with a dataset in the project', async ({ page, backend: _backend }) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('tab', { name: 'Compare', exact: true })).toHaveCount(0)
  await page.getByRole('button', { name: 'Compare with…', exact: true }).click()
  const setup = page.getByRole('dialog', { name: 'Compare two exports' })
  await expect(setup.getByRole('note')).toContainText('steps in the current workflow are not applied')
  const picker = setup.getByLabel('Replacement dataset')
  const option = await picker.getByRole('option', { name: /orders-2025-02/ }).getAttribute('value')
  await picker.selectOption(option!)
  await setup.getByRole('button', { name: 'Review keys and fields' }).click()
  await expect(setup.getByRole('button', { name: 'Open comparison' })).toBeDisabled()
  await setup.getByLabel('Legacy key 1').selectOption('order_id')
  await setup.getByLabel('Replacement key 1').selectOption('order_id')
  const mapped = await setup.getByLabel(/^Replacement for /).all()
  const proposed = await Promise.all(mapped.map((choice) => choice.inputValue()))
  for (const choice of mapped) await choice.selectOption('')
  await expect(setup.getByText('No fields are mapped yet.', { exact: false })).toBeVisible()
  for (const [index, choice] of mapped.entries()) await choice.selectOption(proposed[index]!)
  await setup.getByRole('button', { name: 'Open comparison' }).click()
  await expect(setup).toHaveCount(0)
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'No comparison yet' })).toBeVisible()
  // The first result replaces the focused inline trigger, so the verdict receives focus.
  await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
  await expect(verdictHeading(page)).toBeFocused()
  await expect(verdictHeading(page)).toHaveText('Verified with blockers')
  await expect(page.getByRole('contentinfo')).toHaveCount(0)
})

// Exercise the real backend check before comparison on both the first run and a retry.
test('inline Compare focuses each failure before findings', async ({ page, backend }) => {
  await installFailedCompareFixture(backend, 'before')
  await page.goto('/')
  const name = 'Failed check before compare (e2e)'
  await page.getByText(name, { exact: true }).click()
  await page.getByRole('button', { name, exact: true }).click()
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'No comparison yet' })).toBeVisible()

  const inlineRun = page.getByRole('button', { name: 'Run comparison', exact: true })
  const failure = page.getByText(/^Run \S+ failed before findings were recorded\.$/)
  const failureHeading = page.getByRole('heading', { name: 'Comparison run failed' })
  await inlineRun.click()
  await expect(failure).toBeVisible()
  await expect(failureHeading).toBeFocused()
  const firstFailure = await failure.innerText()
  await expect(page.getByRole('alert')).toContainText(/check failed/i)

  await inlineRun.click()
  await expect(failure).not.toHaveText(firstFailure)
  await expect(failureHeading).toBeFocused()
  await expect(page.getByRole('alert')).toContainText(/check failed/i)
  await expect(page.getByRole('table', { name: 'Compare findings' })).toHaveCount(0)
})

test('a run that fails after comparing explains itself inside the summary at every width', async ({ page, backend }) => {
  await page.goto('/')
  await installFailedCompareFixture(backend)
  await page.reload()
  await page.getByText('Failed check after compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Failed check after compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo')).toContainText('Passed declared checks')
  const primary = page.locator('select').filter({ has: page.locator('option', { hasText: 'ledger-next' }) }).first()
  await primary.selectOption((await primary.locator('option', { hasText: 'ledger-next' }).getAttribute('value'))!)
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo')).toContainText('Check failed')
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()

  const summary = page.getByRole('region', { name: 'Could not verify' })
  const details = summary.getByRole('button', { name: 'Details', exact: true })
  const said = [summary.getByText(/Check failed/), summary.getByRole('button', { name: /values? emptied/ }),
    summary.getByRole('button', { name: /input changes?$/ }), details]
  for (const width of [800, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 })
    await expect(page.getByText('Could not verify')).toHaveCount(1)
    await expect(page.getByRole('contentinfo')).toHaveCount(0)
    for (const item of said) await expect(item).toBeInViewport({ ratio: 1 })
    // Nothing in the block is wider than its box or reaches past the block.
    await expect.poll(() => summary.evaluate((block) => {
      const right = block.getBoundingClientRect().right
      return [...block.querySelectorAll<HTMLElement>('*')].filter((el) => el.clientWidth > 0 && (el.scrollWidth > el.clientWidth + 1 || el.getBoundingClientRect().right > right))
        .map((el) => el.textContent)
    }), { message: `${width}px` }).toEqual([])
    await page.screenshot({ path: `test-results/compare-failed-${width}.png` })
    await details.focus()
    await page.keyboard.press('Enter')
    const history = page.getByRole('heading', { name: 'History' })
    await expect(history).toBeVisible()
    await page.getByRole('button', { name: 'Runs', exact: true }).click()
    await expect(history).toHaveCount(0)
  }
})

test('Open sample installs the invoice migration and finds what the migration broke', async ({ page, backend: _backend }) => {
  await page.goto('/')
  const primary = page.getByRole('button', { name: 'Open sample', exact: true })
  await expect(primary).toHaveAccessibleDescription('Start here Verify an invoice migration')
  await expect(primary).toContainText('Start here', { useInnerText: true })
  await expect(primary).not.toContainText(/recommended start|invoice migration/i, { useInnerText: true })
  await expect(page.getByText('Verify a data migration:', { exact: false })).toBeVisible()
  // Migration samples lead the gallery, and no sample is squeezed or clipped.
  const gallery = page.getByRole('region', { name: 'Samples' }).getByRole('button')
  await expect(gallery).toHaveText([/^Open sample/, 'Balance migration', 'Migration rehearsal', 'Monthly orders',
    'Contact list cleanup', 'Reorder report', 'Statement reconciliation', 'Support response triage'])
  for (const button of await gallery.all()) {
    expect(await button.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  }
  // The whole rehearsal from the keyboard: Run keeps focus after completion.
  await primary.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('contentinfo')).toContainText('Verified with blockers')
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeFocused()
  await page.getByRole('contentinfo').getByRole('button', { name: 'Open findings' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('tab', { name: 'Compare', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('row').filter({ hasText: 'Unexpected' })).toContainText('9001')
})

test('a held Enter does not run the sample or open its findings', async ({ page, backend: _backend }) => {
  await page.goto('/')
  const run = page.getByRole('button', { name: 'Run', exact: true })
  const runBar = page.getByRole('contentinfo')
  await page.getByRole('button', { name: 'Open sample', exact: true }).focus()
  // A second keyboard.down of a key already held is a key repeat.
  await page.keyboard.down('Enter')
  await expect(run).toBeFocused()
  for (let i = 0; i < 5; i++) await page.keyboard.down('Enter')
  await page.waitForTimeout(1000)
  await expect(runBar).toHaveCount(0)
  await page.keyboard.up('Enter')

  await page.keyboard.down('Enter')
  const openFindings = runBar.getByRole('button', { name: 'Open findings' })
  await expect(openFindings).toBeVisible()
  await expect(run).toBeFocused()
  await openFindings.focus()
  for (let i = 0; i < 5; i++) await page.keyboard.down('Enter')
  await page.keyboard.up('Enter')
  await expect(page.getByRole('tab', { name: 'Data', exact: true })).toHaveAttribute('aria-selected', 'true')
})

test('opening a sample with the mouse leaves focus alone', async ({ page, backend: _backend }) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'Open sample', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await expect(page.getByText(/^Rows 1-\d+ of 240/)).toBeVisible()
  await expect(page.locator('body')).toBeFocused()
})

test('a typed tolerance is saved as a number the run accepts', async ({ page, backend }) => {
  await page.goto('/')
  await installCompareFixture(backend)
  await page.reload()
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: /Compare replacement customers/ }).click()

  const tolerance = page.getByLabel('Absolute tolerance').nth(1)
  const save = page.getByRole('button', { name: 'Save step' })
  await tolerance.pressSequentially('0,05')
  await expect(page.getByText('Absolute tolerance must be a number of zero or more')).toBeVisible()
  await expect(save).toBeDisabled()
  await tolerance.clear()
  await tolerance.pressSequentially('30.5')
  await save.click()
  await expect(page.getByText('Saving…')).toHaveCount(0)
  // The run would refuse a tolerance stored as text.
  await expect(page.getByRole('button', { name: 'Run', exact: true })).toBeEnabled()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText('Succeeded').first()).toBeVisible({ timeout: 30_000 })
})

for (const sample of ['Open sample', 'Balance migration', 'Migration rehearsal']) {
  test(`${sample}: legacy and replacement need no sideways scrolling`, async ({ page, backend: _backend }) => {
    await page.goto('/')
    await page.getByRole('button', { name: sample, exact: true }).click()
    await page.getByRole('button', { name: 'Run', exact: true }).click()
    await expect(page.getByRole('contentinfo')).toContainText('Verified with blockers')
    await page.getByRole('tab', { name: 'Compare', exact: true }).click()
    const table = page.getByRole('table', { name: 'Compare findings' })
    for (const width of [800, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      await expect.poll(() => table.evaluate((el) => el.parentElement!.scrollWidth - el.parentElement!.clientWidth), { message: `${width}px` }).toBeLessThanOrEqual(0)
      for (const name of ['Legacy', 'Replacement']) await expect(table.getByRole('columnheader', { name })).toBeInViewport({ ratio: 1 })
    }
    const finding = table.getByRole('button').first()
    for (const key of ['Enter', 'Space']) {
      await finding.focus()
      await page.keyboard.press(key)
      await expect(page.getByRole('dialog', { name: 'Original source rows' })).toBeVisible()
      await page.keyboard.press('Escape')
      await expect(finding).toBeFocused()
    }
  })
}

/** Nothing is painted over the Replacement or Delta cells: each is the top element at its own left, middle and right. */
async function expectUncovered(table: Locator, label: string) {
  const covered = await table.evaluate((el) => [...el.querySelectorAll<HTMLElement>('tbody td:nth-of-type(n+2)')].filter((cell) => {
    cell.scrollIntoView({ block: 'center' })
    const box = cell.getBoundingClientRect()
    return [box.left + 2, box.left + box.width / 2, box.right - 2].some((x) => !cell.contains(document.elementFromPoint(x, box.top + box.height / 2)))
  }).map((cell) => cell.textContent))
  expect(covered, label).toEqual([])
}

for (const width of [800, 1024, 1440]) {
  test(`Open findings leaves Replacement uncovered at ${width}px`, async ({ page, backend: _backend }) => {
    const floating = width < 1440
    await page.setViewportSize({ width, height: 900 })
    await page.goto('/')
    await page.getByRole('button', { name: 'Open sample', exact: true }).click()
    await page.getByRole('button', { name: 'Run', exact: true }).click()
    const runBar = page.getByRole('contentinfo')
    await expect(runBar).toContainText('Verified with blockers')
    const dataTab = page.getByRole('tab', { name: 'Data', exact: true })
    const runs = page.getByRole('button', { name: 'Runs', exact: true })
    const history = page.locator('section[aria-labelledby="run-history"]')
    const compareTab = page.getByRole('tab', { name: 'Compare', exact: true })
    const table = page.getByRole('table', { name: 'Compare findings' })

    await runs.click()
    await history.getByRole('button', { name: 'Open findings' }).focus()
    await page.keyboard.press('Enter')
    await expect(table).toBeVisible()
    await expect(history).toHaveCount(floating ? 0 : 1)
    await expect(verdictHeading(page)).toBeFocused()
    await expectUncovered(table, 'history')

    // Opening Runs by hand from Compare, and the Compare tab itself, leave it open.
    if (floating) await runs.click()
    await expect(history).toBeVisible()
    await compareTab.focus()
    await page.keyboard.press('Enter')
    await expect(history).toBeVisible()

    // The run bar is not on Compare; from Data its link also lands on the result.
    await dataTab.click()
    const fromRunBar = runBar.getByRole('button', { name: 'Open findings' })
    await fromRunBar.focus()
    await page.keyboard.press('Enter')
    await expect(history).toHaveCount(floating ? 0 : 1)
    await expect(verdictHeading(page)).toBeFocused()
    await expect(runBar).toHaveCount(0)
    await expectUncovered(table, 'run bar')
  })
}
