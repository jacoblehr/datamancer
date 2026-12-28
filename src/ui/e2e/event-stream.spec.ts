// Keyboard Reconnect after live updates stop. Method: the connection lookup fails until
// the test flips a window flag; the page clock fast-forwards the backoff schedule, so the
// retry budget runs out without real waiting. Then Reconnect is pressed from the keyboard.
import { expect, test } from './fixtures'

// Longest total backoff across all retries (1+2+4+8+16+30*5 seconds), plus slack.
const RETRY_BUDGET_MS = 181_000

test('keyboard Reconnect restores live updates and moves focus to the view heading', async ({ page, backend }) => {
  void backend
  await page.addInitScript(() => {
    const w = window as unknown as {
      __datamancerLookupDown: boolean
      __TAURI_INTERNALS__: { invoke: (cmd: string, args?: unknown) => Promise<unknown> }
    }
    w.__datamancerLookupDown = true
    const inner = w.__TAURI_INTERNALS__.invoke
    w.__TAURI_INTERNALS__.invoke = (cmd, args) =>
      cmd === 'get_backend_connection' && w.__datamancerLookupDown
        ? Promise.reject(new Error('lookup down for test'))
        : inner(cmd, args)
  })
  await page.clock.install()
  await page.goto('/')
  await page.clock.runFor(RETRY_BUDGET_MS)

  const offBanner = page.getByRole('status').filter({ hasText: 'Live updates are off' })
  await expect(offBanner).toBeVisible()
  await page.evaluate(() => { (window as unknown as { __datamancerLookupDown: boolean }).__datamancerLookupDown = false })

  const reconnect = offBanner.getByRole('button', { name: 'Reconnect' })
  await reconnect.focus()
  await page.keyboard.press('Enter')

  // The banner clears once the socket opens, and focus moves to the view heading.
  await expect(page.getByRole('status').filter({ hasText: 'Live updates are off' })).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeFocused()
})

test('a shell restart that clears the banner moves focus from the banner box to the view heading', async ({ page, backend }) => {
  void backend
  await page.goto('/')
  const banner = page.getByRole('status').filter({ hasText: 'The data engine stopped unexpectedly' })
  // The shell reports an exit. Retry the emit: the banner's listener registers asynchronously after mount.
  await expect(async () => {
    await page.evaluate(() => {
      (window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void })
        .__emitTauriEvent('backend://exited', 'Some(1)')
    })
    await expect(banner).toBeVisible({ timeout: 1_000 })
  }).toPass({ timeout: 20_000 })
  await banner.focus()
  await expect(banner).toBeFocused()

  // The restart clears the banner while the box holds focus; focus must not fall to the body.
  await page.evaluate(() => {
    (window as unknown as { __emitTauriEvent: (event: string, payload: unknown) => void })
      .__emitTauriEvent('backend://restarted', null)
  })
  await expect(banner).toHaveCount(0)
  await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeFocused()
})

