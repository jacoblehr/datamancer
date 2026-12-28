import { join } from 'node:path'
import { expect, installCompareFixture, test } from './fixtures'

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
  await expect(page.getByRole('contentinfo')).toHaveCount(0)
  const state = await page.evaluate(() => (window as unknown as { runStatusTest: { posts: number } }).runStatusTest.posts)
  expect(state).toBe(1)
  for (const theme of ['dark', 'light']) {
    await page.evaluate((value) => document.documentElement.setAttribute('data-theme', value), theme)
    const contrast = await status.getByText('Run status unknown', { exact: true }).evaluate((label) => {
      const channels = (color: string) => (color.match(/[\d.]+/g) ?? []).map(Number)
      const luminosity = (rgb: number[]) => rgb.slice(0, 3).reduce((value, channel, index) => {
        const s = channel / 255
        return value + (s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4) * [0.2126, 0.7152, 0.0722][index]
      }, 0)
      let background = channels(getComputedStyle(document.documentElement).getPropertyValue('--surface'))
      const ancestors: Element[] = []
      for (let el = label.parentElement; el; el = el.parentElement) ancestors.unshift(el)
      for (const el of ancestors) {
        const rgba = channels(getComputedStyle(el).backgroundColor)
        const alpha = rgba[3] ?? 1
        if (rgba.length >= 3) background = background.map((channel, index) => channel * (1 - alpha) + rgba[index] * alpha)
      }
      const text = luminosity(channels(getComputedStyle(label).color))
      const backdrop = luminosity(background)
      return (Math.max(text, backdrop) + 0.05) / (Math.min(text, backdrop) + 0.05)
    })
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
  await setMode('online')
  await page.clock.runFor(16_000)
  await expect(status).toHaveCount(0)
  await expect(summary.getByRole('button', { name: 'Run comparison' })).toBeEnabled()

  async function setMode(mode: string) {
    await page.evaluate((value) => { (window as unknown as { runStatusTest: { mode: string } }).runStatusTest.mode = value }, mode)
  }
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
