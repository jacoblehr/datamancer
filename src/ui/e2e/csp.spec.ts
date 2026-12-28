import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { expect, test } from './fixtures'
import { previewPort } from './ports'

// The production build must run under the release CSP from tauri.conf.json
// (no inline or remote scripts). This serves the built UI (vite preview) with
// that policy and fails on any violation while using the app.
const tauriConf = JSON.parse(readFileSync(resolve(import.meta.dirname, '../../../src-tauri/tauri.conf.json'), 'utf8')) as {
  app: { security: { csp: string } }
}
// The webview's own origin replaces 'self'; Tauri's IPC schemes don't exist
// in a browser, and the stand-in bridge never uses them.
const csp = tauriConf.app.security.csp

test.use({ baseURL: `http://localhost:${previewPort}` })

test('the production build runs under the release CSP', async ({ page, backend }) => {
  void backend
  const violations: string[] = []
  await page.exposeFunction('__cspViolation', (v: string) => violations.push(v))
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      const report = (window as unknown as { __cspViolation: (v: string) => void }).__cspViolation
      report(`${e.violatedDirective} blocked ${e.blockedURI || 'inline'}`)
    })
  })
  await page.route('**/*', async (route) => {
    const response = await route.fetch()
    const headers = { ...response.headers() }
    if (route.request().resourceType() === 'document') headers['content-security-policy'] = csp
    await route.fulfill({ response, headers })
  })

  await page.goto('/')
  await page.getByRole('button', { name: 'Monthly orders', exact: true }).click()
  await expect(page.getByText(/^Rows 1-39 of 39/)).toBeVisible()
  await page.getByRole('button', { name: 'Run', exact: true }).click()
  await expect(page.getByText(/39 rows in → 30 out/)).toBeVisible()
  await page.getByRole('tab', { name: 'Profile' }).click()
  await page.waitForTimeout(1000)
  expect(violations).toEqual([])
})
