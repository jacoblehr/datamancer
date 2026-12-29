import { join } from 'node:path'
import type { Locator } from '@playwright/test'
import { expect, installCompareFixture, test } from './fixtures'

async function textContrast(locator: Locator): Promise<number> {
  return locator.evaluate((label) => {
    const channels = (color: string) => (color.match(/[\d.]+/g) ?? []).map(Number)
    const luminosity = (rgb: number[]) => rgb.slice(0, 3).reduce((value, channel, index) => {
      const s = channel / 255
      return value + (s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4) * [0.2126, 0.7152, 0.0722][index]
    }, 0)
    // Account for translucent tints over their actual rendered surfaces.
    let background = channels(getComputedStyle(document.documentElement).getPropertyValue('--surface'))
    const ancestors: Element[] = []
    for (let el: Element | null = label; el; el = el.parentElement) ancestors.unshift(el)
    for (const el of ancestors) {
      const rgba = channels(getComputedStyle(el).backgroundColor)
      const alpha = rgba[3] ?? 1
      if (rgba.length >= 3) background = background.map((channel, index) => channel * (1 - alpha) + rgba[index] * alpha)
    }
    const text = luminosity(channels(getComputedStyle(label).color))
    const backdrop = luminosity(background)
    return (Math.max(text, backdrop) + 0.05) / (Math.min(text, backdrop) + 0.05)
  })
}

// Hold one run's status at the bridge, not the UI. The real built UI keeps its
// previous Compare result and must eventually use the backend's real record.
test('Compare preserves findings during long waits and recovers without another submit', async ({ page, backend }, testInfo) => {
  const fixture = await installCompareFixture(backend)
  await page.goto('/')
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo').getByText('Succeeded', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  const summary = page.getByRole('region', { name: 'Passed declared checks' })
  await expect(summary).toBeVisible()

  await page.clock.install()
  await page.evaluate((workflowId) => {
    type BridgeRun = { id: string; status: string }
    type Bridge = { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
    const browser = window as unknown as { __TAURI_INTERNALS__: Bridge; runStatusTest: { mode: string; posts: number } }
    const bridge = browser.__TAURI_INTERNALS__
    const original = bridge.invoke.bind(bridge)
    let started: BridgeRun | undefined
    browser.runStatusTest = { mode: 'hold', posts: 0 }
    bridge.invoke = async (cmd, args) => {
      if (cmd === 'invoke_backend' && args?.method === 'POST' && args.path === `/workflows/${workflowId}/run`) {
        browser.runStatusTest.posts++
        started = await original(cmd, args) as BridgeRun
        return started
      }
      if (cmd === 'invoke_backend' && started && args?.method === 'GET' && args.path === `/runs/${started.id}`) {
        if (browser.runStatusTest.mode === 'hold') return started
        if (browser.runStatusTest.mode === 'offline') throw { status: 503, message: 'Offline in test' }
      }
      return original(cmd, args)
    }
  }, fixture.workflowId)

  await summary.getByRole('button', { name: 'Run comparison' }).click()
  const status = summary.getByRole('status').filter({ hasText: /Run in progress|Run status unknown/ })
  const comparison = summary.getByRole('button', { name: 'Run comparison' })
  await expect(status).toContainText('It may be waiting for another run.')
  await expect(comparison).toHaveAttribute('aria-disabled', 'true')
  await expect(comparison).toBeFocused()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Control+Enter')
  await page.keyboard.press('Control+k')
  const palette = page.getByRole('dialog', { name: 'Command palette' })
  await expect(palette).toBeVisible()
  await expect(palette.getByRole('option', { name: /Run workflow/ })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.clock.runFor(180_000)
  await expect(status).toContainText('Taking longer than usual. You can keep working.')
  await expect(summary.getByText('Showing the previous run. A newer run is in progress.')).toBeVisible()

  const directory = process.env.RUN_STATUS_ARTIFACTS ?? testInfo.outputDir
  await page.screenshot({ path: join(directory, 'compare-long-wait.png') })
  await setMode('offline')
  await page.clock.runFor(3000)
  await expect(status).toContainText('Reconnecting…')
  await page.clock.runFor(37_000)
  await expect(status).toContainText('Run status unknown')
  await expect(summary.getByRole('button', { name: 'Check status' })).toBeVisible()
  await expect(summary.getByRole('button', { name: 'Cancel run' })).toBeVisible()
  await expect(page.getByRole('contentinfo')).toHaveText('Run on a new file…')
  const state = await page.evaluate(() => (window as unknown as { runStatusTest: { posts: number } }).runStatusTest.posts)
  expect(state).toBe(1)
  for (const theme of ['dark', 'light']) {
    await page.evaluate((value) => document.documentElement.setAttribute('data-theme', value), theme)
    const contrast = await textContrast(status.getByText('Run status unknown', { exact: true }))
    expect(contrast).toBeGreaterThanOrEqual(4.5)
    for (const width of [800, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      expect(await status.evaluate((el) => {
        const actions = el.parentElement!
        const available = actions.getBoundingClientRect()
        return el.scrollWidth <= el.clientWidth && [...actions.querySelectorAll('button')].every((button) => {
          const rect = button.getBoundingClientRect()
          return rect.left >= available.left && rect.right <= available.right + 1
        })
      })).toBe(true)
      await page.screenshot({ path: join(directory, `compare-unknown-${theme}-${width}.png`) })
    }
  }
  // A same-view control chosen while the inline run was pending keeps focus.
  const compareTab = page.getByRole('tab', { name: 'Compare', exact: true })
  await compareTab.focus()
  await setMode('online')
  await page.clock.runFor(16_000)
  await expect(status).toHaveCount(0)
  await expect(summary.getByRole('button', { name: 'Run comparison' })).toBeEnabled()
  await expect(compareTab).toBeFocused()

  async function setMode(mode: string) {
    await page.evaluate((value) => { (window as unknown as { runStatusTest: { mode: string } }).runStatusTest.mode = value }, mode)
  }
})

for (const selection of ['default', 'historical'] as const) {
  // Reopen with a real passing result, then deliver an external run's status at
  // the bridge so discovery and reconciliation run without a local submit.
  test(`Compare shows a discovered run's failure with ${selection} evidence`, async ({ page, backend }) => {
    const { workflowId } = await installCompareFixture(backend)
    const workflowName = 'Flagship customer compare (e2e)'
    await page.goto('/')
    await page.getByText(workflowName, { exact: true }).click()
    const workflow = page.getByRole('button', { name: workflowName, exact: true })
    await workflow.click()
    await page.getByRole('button', { name: 'Run', exact: true }).click()
    await expect(page.getByRole('contentinfo').getByText('Succeeded', { exact: true })).toBeVisible()
    await page.getByRole('button', { name: `Close ${workflowName}`, exact: true }).click()

    const runId = 'discovered-compare-run'
    await page.evaluate(({ workflowId, runId }) => {
      type Bridge = { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
      const browser = window as unknown as { __TAURI_INTERNALS__: Bridge; failDiscoveredRun: boolean }
      const bridge = browser.__TAURI_INTERNALS__
      const original = bridge.invoke.bind(bridge)
      const active = {
        id: runId, workflowId, status: 'running', phase: 'execute', inputFiles: {},
        startedAt: new Date().toISOString(), metrics: { rowsIn: 0, rowsOut: 0, duration: 0 },
      }
      browser.failDiscoveredRun = false
      bridge.invoke = async (cmd, args) => {
        if (cmd === 'invoke_backend' && args?.method === 'GET') {
          if (args.path === `/workflows/${workflowId}/runs?limit=1&status=running`) {
            return browser.failDiscoveredRun ? [] : [active]
          }
          if (args.path === `/runs/${runId}`) {
            return browser.failDiscoveredRun
              ? { ...active, status: 'failed', finishedAt: new Date().toISOString(), error: 'Run interrupted before comparison' }
              : active
          }
        }
        return original(cmd, args)
      }
    }, { workflowId, runId })

    await workflow.click()
    await expect(page.getByRole('contentinfo').getByText('Run in progress', { exact: true })).toBeVisible()
    await page.getByRole('tab', { name: 'Compare', exact: true }).click()
    const priorPass = page.getByRole('region', { name: 'Passed declared checks' })
    await expect(priorPass).toBeVisible()
    await expect(priorPass.getByText('Showing the previous run. A newer run is in progress.')).toBeVisible()
    if (selection === 'historical') {
      await page.getByRole('button', { name: 'Runs', exact: true }).click()
      await page.locator('section[aria-labelledby="run-history"]').getByRole('button', { name: 'Open findings' }).click()
    } else {
      // Discovery did not originate from a focused inline trigger.
      await page.getByRole('tab', { name: 'Compare', exact: true }).blur()
      await expect(page.locator('body')).toBeFocused()
    }

    await page.evaluate(() => { (window as unknown as { failDiscoveredRun: boolean }).failDiscoveredRun = true })
    if (selection === 'default') {
      await expect(page.getByRole('heading', { name: 'Comparison run failed' })).toBeVisible()
      await expect(page.getByText(`Run ${runId} failed before findings were recorded.`)).toBeVisible()
      await expect(page.getByText('Run interrupted before comparison', { exact: true })).toBeVisible()
      await expect(priorPass).toHaveCount(0)
      await expect(page.getByRole('table', { name: 'Compare findings' })).toHaveCount(0)
      await expect(page.locator('body')).toBeFocused()
    } else {
      await expect(priorPass.getByRole('status').filter({ hasText: 'Showing historical evidence. The newer run failed.' })).toBeVisible()
      await expect(priorPass).toBeVisible()
    }
  })
}

for (const [status, heading] of [
  ['cancelled', 'Comparison run cancelled'],
  ['succeeded', 'Compare findings unavailable'],
] as const) {
  // Substitute a terminal response without findings at the bridge after a real
  // inline submit, so no click on Cancel can move focus off the inline trigger.
  test(`inline Compare focuses the ${heading.toLowerCase()} card`, async ({ page, backend }) => {
    const { workflowId } = await installCompareFixture(backend)
    const name = 'Flagship customer compare (e2e)'
    await page.goto('/')
    await page.getByText(name, { exact: true }).click()
    await page.getByRole('button', { name, exact: true }).click()
    await page.getByRole('tab', { name: 'Compare', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'No comparison yet' })).toBeVisible()

    await page.evaluate(({ workflowId, status }) => {
      type Bridge = { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
      type RunRecord = { id: string; status: string }
      const { __TAURI_INTERNALS__: bridge } = window as unknown as { __TAURI_INTERNALS__: Bridge }
      const original = bridge.invoke.bind(bridge)
      let runId: string | undefined
      bridge.invoke = async (cmd, args) => {
        const result = await original(cmd, args)
        if (cmd !== 'invoke_backend') return result
        if (args?.method === 'POST' && args.path === `/workflows/${workflowId}/run`) {
          runId = (result as RunRecord).id
        }
        if (runId && args?.method === 'GET' && args.path === `/runs/${runId}` && (result as RunRecord).status === 'succeeded') {
          return { ...result as RunRecord, status, compareSummaries: undefined }
        }
        return result
      }
    }, { workflowId, status })

    await page.getByRole('button', { name: 'Run comparison', exact: true }).click()
    await expect(page.getByRole('heading', { name: heading }).and(page.locator('[data-compare-summary]'))).toBeFocused()
  })
}

// Lose the first comparison submit at the bridge. The previous result stays
// visible until an explicit retry returns a new result from the real backend.
test('Compare preserves its previous result and recovers from a lost submit', async ({ page, backend }, testInfo) => {
  const { workflowId } = await installCompareFixture(backend)
  await page.goto('/')
  await page.getByText('Flagship customer compare (e2e)', { exact: true }).click()
  await page.getByRole('button', { name: 'Flagship customer compare (e2e)', exact: true }).click()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByRole('contentinfo').getByText('Succeeded', { exact: true })).toBeVisible()
  await page.getByRole('tab', { name: 'Compare', exact: true }).click()
  const summary = page.getByRole('region', { name: 'Passed declared checks' })
  const runLabel = summary.locator('[title^="Run "]')
  await expect(runLabel).toBeVisible()
  const previousRun = (await runLabel.getAttribute('title')) ?? ''
  expect(previousRun).toMatch(/^Run \S+$/)

  await page.evaluate((id) => {
    type Bridge = { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
    const browser = window as unknown as { __TAURI_INTERNALS__: Bridge; compareSubmitCount: number }
    const bridge = browser.__TAURI_INTERNALS__
    const original = bridge.invoke.bind(bridge)
    browser.compareSubmitCount = 0
    bridge.invoke = async (cmd, args) => {
      if (cmd === 'invoke_backend' && args?.method === 'POST' && args.path === `/workflows/${id}/run`) {
        if (++browser.compareSubmitCount === 1) throw { status: 0, message: 'No acknowledgement in test' }
      }
      return original(cmd, args)
    }
  }, workflowId)

  const comparison = summary.getByRole('button', { name: 'Run comparison' })
  await comparison.click()
  await expect(summary.getByRole('status').filter({ hasText: 'Couldn’t confirm that your run started' })).toBeVisible()
  await expect(runLabel).toHaveAttribute('title', previousRun)
  await expect(comparison).toHaveAttribute('aria-disabled', 'true')
  const directory = process.env.RUN_STATUS_ARTIFACTS ?? testInfo.outputDir
  await page.screenshot({ path: join(directory, 'compare-lost-submit.png') })
  await summary.getByRole('button', { name: 'Start again…' }).click()
  const dialog = page.getByRole('dialog', { name: 'Start another run?' })
  const confirm = dialog.getByRole('button', { name: 'Start another run', exact: true })
  await expect(confirm).toBeVisible()
  // Sample the endpoint colors, not an intermediate frame of the hover transition.
  await confirm.evaluate((button) => { button.style.transitionDuration = '0s' })
  const measurements: Record<string, { rest: number; hover: number }> = {}
  for (const theme of ['dark', 'light']) {
    await page.mouse.move(0, 0)
    await page.evaluate((value) => document.documentElement.setAttribute('data-theme', value), theme)
    const rest = await textContrast(confirm)
    await page.screenshot({ path: join(directory, `compare-confirm-restart-${theme}.png`) })
    await confirm.hover()
    const hover = await textContrast(confirm)
    measurements[theme] = { rest, hover }
    expect(rest, `${theme} restart confirmation at rest`).toBeGreaterThanOrEqual(4.5)
    expect(hover, `${theme} restart confirmation on hover`).toBeGreaterThanOrEqual(4.5)
  }
  await testInfo.attach('Restart confirmation contrast ratios', { body: JSON.stringify(measurements), contentType: 'application/json' })

  await confirm.click()
  await expect(comparison).toBeEnabled()
  await expect(runLabel).not.toHaveAttribute('title', previousRun)
  await expect(runLabel).toHaveAttribute('title', /^Run \S+$/)
  expect(await page.evaluate(() => (window as unknown as { compareSubmitCount: number }).compareSubmitCount)).toBe(2)
})

// Drop the start acknowledgement without assigning any record to the attempt.
test('lost start requires explicit confirmation and Cancel is the default', async ({ page, backend: _backend }, testInfo) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  const run = page.getByRole('button', { name: 'Run', exact: true })
  await expect(run).toBeEnabled()
  await page.evaluate(() => {
    type Bridge = { invoke: (cmd: string, args?: Record<string, unknown>) => Promise<unknown> }
    const browser = window as unknown as { __TAURI_INTERNALS__: Bridge; submitCount: number }
    const bridge = browser.__TAURI_INTERNALS__
    const original = bridge.invoke.bind(bridge)
    browser.submitCount = 0
    bridge.invoke = async (cmd, args) => {
      if (cmd === 'invoke_backend' && args?.method === 'POST' && /^\/workflows\/[^/]+\/run$/.test(String(args.path))) {
        if (++browser.submitCount === 1) throw { status: 0, message: 'No acknowledgement in test' }
      }
      return original(cmd, args)
    }
  })
  await run.click()
  const footer = page.getByRole('contentinfo')
  const restart = footer.getByRole('button', { name: 'Start again…' })
  await expect(footer.getByText('Couldn’t confirm that your run started')).toBeVisible()
  await expect(footer.getByRole('button', { name: 'Check again' })).toBeVisible()
  await expect(footer.getByRole('button', { name: 'Open Runs' })).toBeVisible()
  await expect(footer.getByRole('button', { name: 'Cancel run' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Status unknown', exact: true })).toHaveAttribute('aria-disabled', 'true')
  const directory = process.env.RUN_STATUS_ARTIFACTS ?? testInfo.outputDir
  await page.setViewportSize({ width: 800, height: 900 })
  await page.screenshot({ path: join(directory, 'data-lost-start-800.png') })
  await restart.click()
  const dialog = page.getByRole('dialog', { name: 'Start another run?' })
  await expect(dialog).toContainText('The earlier attempt may already have run, or may still start. Starting again could create a duplicate run.')
  await expect(dialog.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused()
  await page.screenshot({ path: join(directory, 'data-confirm-start-again-800.png') })
  await page.keyboard.press('Enter')
  await expect(dialog).toHaveCount(0)
  await expect(restart).toBeFocused()
  await expect.poll(() => page.evaluate(() => (window as unknown as { submitCount: number }).submitCount)).toBe(1)
  await page.keyboard.press('Enter')
  await dialog.getByRole('button', { name: 'Start another run', exact: true }).click()
  await expect(footer.getByText('Succeeded', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => (window as unknown as { submitCount: number }).submitCount)).toBe(2)
})
