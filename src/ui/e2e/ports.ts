/**
 * Fixed ports for the Playwright web servers. Each checkout owns these ports:
 * a server already listening on them is never reused unless E2E_REUSE_SERVERS=1
 * opts in, so a stale Vite or preview from another worktree cannot answer these
 * tests. The backend's WebSocket origin allowlist (src/backend/events/hub.go)
 * trusts only the 5173 dev origin, so other ports cannot be routed to: setting
 * an override fails the run instead of silently disabling live events.
 */

for (const name of ['E2E_DEV_PORT', 'E2E_PREVIEW_PORT']) {
  if (process.env[name] !== undefined) {
    throw new Error(`${name} is not supported: the backend trusts only the dev origin on port 5173 (src/backend/events/hub.go), so live events would be disabled on another port. Free the port instead.`)
  }
}

export const devPort = 5173
export const previewPort = 4173

/** Explicit opt-in only: reusing a running server is never the default. */
export const reuseExistingServers = process.env.E2E_REUSE_SERVERS === '1'
