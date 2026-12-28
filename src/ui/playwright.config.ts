import { defineConfig, devices } from '@playwright/test'
import { devPort, previewPort, reuseExistingServers } from './e2e/ports'

// Browser smoke tests: the real Go backend behind a stand-in for the Tauri
// bridge (see e2e/fixtures.ts). Run with `npm run e2e` (needs Go).
// Servers are never reused by default: if a port is occupied, the run fails
// instead of testing another checkout's frontend. E2E_REUSE_SERVERS=1 opts in.
export default defineConfig({
  testDir: 'e2e',
  timeout: 120_000,
  expect: { timeout: 20_000 },
  fullyParallel: false,
  workers: 1,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: `http://localhost:${devPort}`,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    ...devices['Desktop Chrome'],
    viewport: { width: 1440, height: 900 },
  },
  webServer: [
    {
      command: `npx vite --port ${devPort} --strictPort`,
      url: `http://localhost:${devPort}`,
      reuseExistingServer: reuseExistingServers,
      timeout: 60_000,
    },
    {
      // The production bundle, for the release-CSP check (e2e/csp.spec.ts).
      command: `npx vite build && npx vite preview --port ${previewPort} --strictPort`,
      url: `http://localhost:${previewPort}`,
      reuseExistingServer: reuseExistingServers,
      timeout: 180_000,
    },
  ],
})
