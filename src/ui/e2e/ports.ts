/**
 * Ports for the Playwright web servers. Each checkout owns its ports: a server
 * already listening on them is never reused unless E2E_REUSE_SERVERS=1 opts in,
 * so a stale Vite or preview from another worktree cannot answer these tests.
 * Set E2E_DEV_PORT or E2E_PREVIEW_PORT to route to other ports explicitly.
 */

function port(name: string, fallback: number): number {
  const raw = process.env[name]
  if (raw === undefined || raw === '') return fallback
  if (!/^\d+$/.test(raw)) throw new Error(`${name} must be a TCP port number, got ${JSON.stringify(raw)}`)
  const value = Number(raw)
  if (value < 1 || value > 65535) throw new Error(`${name} must be between 1 and 65535, got ${value}`)
  return value
}

export const devPort = port('E2E_DEV_PORT', 5173)
export const previewPort = port('E2E_PREVIEW_PORT', 4173)

/** Explicit opt-in only: reusing a running server is never the default. */
export const reuseExistingServers = process.env.E2E_REUSE_SERVERS === '1'
