// Regression tests for the event stream reconnect policy. Method: drive
// startBackendEventStream with fake timers, a fake Tauri lookup, a fake
// WebSocket, and a captured restart listener, then assert the exact call times.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  EventTypes,
  MAX_RECONNECT_ATTEMPTS,
  getEventStreamStatus,
  retryBackendEventStream,
  startBackendEventStream,
  type BackendEventStreamDeps,
} from '../useBackendEvents'

class FakeSocket {
  static instances: FakeSocket[] = []
  onopen: (() => void) | null = null
  onmessage: ((msg: { data: string }) => void) | null = null
  onerror: (() => void) | null = null
  onclose: (() => void) | null = null
  closed = false
  constructor(readonly url: string, readonly protocols: string[]) {
    FakeSocket.instances.push(this)
  }
  close() {
    this.closed = true
  }
}

interface Harness {
  deps: BackendEventStreamDeps
  events: Array<{ type: string }>
  lookupCalls: number[]
  restartHandler: () => void
  stop: () => void
}

// Each test starts with a fresh harness and a clock at zero.
function startHarness(lookupOk: () => boolean): Harness {
  const harness = {
    events: [] as Array<{ type: string }>,
    lookupCalls: [] as number[],
    restartHandler: () => {},
  } as Harness
  harness.deps = {
    invoke: async (command) => {
      expect(command).toBe('get_backend_connection')
      harness.lookupCalls.push(Date.now())
      if (!lookupOk()) throw new Error('backend not ready')
      return { port: 4100, token: 'token-1' }
    },
    listen: async (event, handler) => {
      expect(event).toBe('backend://restarted')
      harness.restartHandler = handler
      return () => {}
    },
    createSocket: (url, protocols) => new FakeSocket(url, protocols) as unknown as WebSocket,
    dispatch: (event) => { harness.events.push(event) },
  }
  harness.stop = startBackendEventStream(harness.deps)
  return harness
}

// Lets queued promise callbacks (the async invoke and listen) run.
async function flush() {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

function latestSocket(): FakeSocket {
  const socket = FakeSocket.instances[FakeSocket.instances.length - 1]
  if (!socket) throw new Error('no socket was created')
  return socket
}

describe('backend event stream reconnect policy', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    FakeSocket.instances = []
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('retries after a failed connection lookup during a backend restart', async () => {
    let lookupsOk = false
    const harness = startHarness(() => lookupsOk)
    await flush()
    expect(harness.lookupCalls).toHaveLength(1)
    expect(FakeSocket.instances).toHaveLength(0)

    // Backend comes back before the first 1s retry fires.
    lookupsOk = true
    await vi.advanceTimersByTimeAsync(1_000)
    await flush()
    expect(harness.lookupCalls).toHaveLength(2)
    expect(latestSocket().url).toBe('ws://127.0.0.1:4100/events')
    expect(latestSocket().protocols).toEqual(['datamancer.events', 'datamancer.token.token-1'])
    harness.stop()
  })

  it('backs off exponentially with a 30s cap and stops at the attempt limit', async () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const harness = startHarness(() => false)
    await flush()
    // Expected lookup times: t=0, then +1s, +2s, +4s, +8s, +16s, then +30s (capped) for the rest.
    const gapsMs = [1_000, 2_000, 4_000, 8_000, 16_000, 30_000, 30_000, 30_000, 30_000, 30_000]
    expect(gapsMs).toHaveLength(MAX_RECONNECT_ATTEMPTS)
    for (const gapMs of gapsMs) {
      await vi.advanceTimersByTimeAsync(gapMs)
      await flush()
    }
    // One initial lookup plus one per allowed retry; nothing more is scheduled after the cap.
    expect(harness.lookupCalls).toHaveLength(MAX_RECONNECT_ATTEMPTS + 1)
    const gaps = harness.lookupCalls.slice(1).map((time, index) => time - harness.lookupCalls[index])
    expect(gaps).toEqual(gapsMs)

    await vi.advanceTimersByTimeAsync(10 * 60_000)
    await flush()
    expect(harness.lookupCalls).toHaveLength(MAX_RECONNECT_ATTEMPTS + 1)
    expect(getEventStreamStatus()).toBe('stopped')
    expect(errorSpy).toHaveBeenCalledWith(expect.stringContaining(`${MAX_RECONNECT_ATTEMPTS} reconnect attempts`))
    harness.stop()
  })

  it('recovers after the retry cap when a restart event arrives', async () => {
    let lookupsOk = false
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const harness = startHarness(() => lookupsOk)
    await flush()
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')
    const callsAtCap = harness.lookupCalls.length

    // The restart event resets the budget and reconnects immediately, without waiting for a timer.
    lookupsOk = true
    harness.restartHandler()
    await flush()
    expect(harness.lookupCalls).toHaveLength(callsAtCap + 1)
    expect(FakeSocket.instances).toHaveLength(1)

    latestSocket().onopen?.()
    expect(getEventStreamStatus()).toBe('live')
    harness.stop()
  })

  it('reports stopped only after the cap and clears when a socket opens', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    let lookupsOk = true
    const harness = startHarness(() => lookupsOk)
    await flush()
    latestSocket().onopen?.()
    expect(getEventStreamStatus()).toBe('live')

    // Socket drops and every later lookup fails: the degraded state appears only after the budget is spent.
    lookupsOk = false
    latestSocket().onclose?.()
    await vi.advanceTimersByTimeAsync(60_000)
    await flush()
    expect(getEventStreamStatus()).toBe('live')
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')

    lookupsOk = true
    harness.restartHandler()
    await flush()
    latestSocket().onopen?.()
    expect(getEventStreamStatus()).toBe('live')
    harness.stop()
  })

  it('does not reconnect from a replaced socket that closes late', async () => {
    const lookupsOk = true
    const harness = startHarness(() => lookupsOk)
    await flush()
    const staleSocket = latestSocket()
    staleSocket.onopen?.()

    // A restart replaces the socket; the old socket's close must not schedule another connect.
    harness.restartHandler()
    await flush()
    expect(staleSocket.closed).toBe(true)
    const lookupsBefore = harness.lookupCalls.length
    staleSocket.onclose?.()
    await vi.advanceTimersByTimeAsync(60_000)
    await flush()
    expect(harness.lookupCalls).toHaveLength(lookupsBefore)
    harness.stop()
  })

  it('manual retry from stopped resets the budget, shows reconnecting, and clears on open', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const harness = startHarness(() => false)
    await flush()
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')
    const callsAtCap = harness.lookupCalls.length

    retryBackendEventStream()
    await flush()
    expect(getEventStreamStatus()).toBe('reconnecting')
    expect(harness.lookupCalls).toHaveLength(callsAtCap + 1)
    // A second click while the attempt runs must not start another lookup.
    retryBackendEventStream()
    await flush()
    expect(harness.lookupCalls).toHaveLength(callsAtCap + 1)

    // The failed attempt backs off again from the base delay: the budget was reset, not carried over.
    await vi.advanceTimersByTimeAsync(1_000)
    await flush()
    expect(harness.lookupCalls).toHaveLength(callsAtCap + 2)
    harness.stop()
  })

  it('returns to stopped when a manual retry exhausts the budget again', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    const harness = startHarness(() => false)
    await flush()
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    retryBackendEventStream()
    await flush()
    expect(getEventStreamStatus()).toBe('reconnecting')
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')
    harness.stop()
  })

  it('ignores a manual retry while live', async () => {
    const harness = startHarness(() => true)
    await flush()
    latestSocket().onopen?.()
    const lookupsBefore = harness.lookupCalls.length
    retryBackendEventStream()
    await flush()
    expect(getEventStreamStatus()).toBe('live')
    // Retry only applies from stopped; a live stream is not reconnected by the button.
    expect(harness.lookupCalls).toHaveLength(lookupsBefore)
    harness.stop()
  })

  it('stops all retries and listeners on cleanup', async () => {
    const lookupsOk = false
    const harness = startHarness(() => lookupsOk)
    await flush()
    harness.stop()
    await vi.advanceTimersByTimeAsync(60_000)
    await flush()
    expect(harness.lookupCalls).toHaveLength(1)
  })
})

// Reconnect signal: the connection.reconnected event announces every open after a drop, failure, or restart.
describe('connection.reconnected signal', () => {
  const reconnectedCount = (events: Array<{ type: string }>) =>
    events.filter((event) => event.type === EventTypes.Reconnected).length

  beforeEach(() => {
    vi.useFakeTimers()
    FakeSocket.instances = []
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('does not announce the first open of a session', async () => {
    const harness = startHarness(() => true)
    await flush()
    latestSocket().onopen?.()
    expect(reconnectedCount(harness.events)).toBe(0)
    harness.stop()
  })

  it('announces an open that follows a failed lookup', async () => {
    let lookupsOk = false
    const harness = startHarness(() => lookupsOk)
    await flush()
    lookupsOk = true
    await vi.advanceTimersByTimeAsync(1_000)
    await flush()
    latestSocket().onopen?.()
    expect(reconnectedCount(harness.events)).toBe(1)
    harness.stop()
  })

  it('announces an open after the socket drops', async () => {
    const harness = startHarness(() => true)
    await flush()
    latestSocket().onopen?.()
    latestSocket().onclose?.()
    await vi.advanceTimersByTimeAsync(1_000)
    await flush()
    latestSocket().onopen?.()
    expect(reconnectedCount(harness.events)).toBe(1)
    harness.stop()
  })

  it('announces an open after a manual Reconnect from stopped', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    let lookupsOk = false
    const harness = startHarness(() => lookupsOk)
    await flush()
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')
    lookupsOk = true
    retryBackendEventStream()
    await flush()
    latestSocket().onopen?.()
    expect(reconnectedCount(harness.events)).toBe(1)
    harness.stop()
  })

  it('announces an open after a backend restart event', async () => {
    let lookupsOk = true
    const harness = startHarness(() => lookupsOk)
    await flush()
    latestSocket().onopen?.()
    lookupsOk = true
    harness.restartHandler()
    await flush()
    latestSocket().onopen?.()
    expect(reconnectedCount(harness.events)).toBe(1)
    harness.stop()
  })

  it('recovers from a restart after the retry limit when the first attempt failed', async () => {
    vi.spyOn(console, 'error').mockImplementation(() => {})
    let lookupsOk = false
    const harness = startHarness(() => lookupsOk)
    await flush()
    // The very first attempt failed and the budget ran out before any socket opened.
    await vi.advanceTimersByTimeAsync(181_000)
    await flush()
    expect(getEventStreamStatus()).toBe('stopped')
    expect(FakeSocket.instances).toHaveLength(0)

    lookupsOk = true
    harness.restartHandler()
    await flush()
    expect(getEventStreamStatus()).toBe('reconnecting')
    expect(FakeSocket.instances).toHaveLength(1)
    latestSocket().onopen?.()
    expect(getEventStreamStatus()).toBe('live')
    expect(reconnectedCount(harness.events)).toBe(1)
    harness.stop()
  })

  it('ignores a lookup still pending when a restart starts a newer one', async () => {
    // Two lookups are in flight: the older one resolves last and must not open a socket.
    const resolvers: Array<(connection: { port: number; token: string }) => void> = []
    const deps: BackendEventStreamDeps = {
      invoke: () => new Promise((resolve) => { resolvers.push(resolve) }),
      listen: async (_event, handler) => {
        restartHandler = handler
        return () => {}
      },
      createSocket: (url, protocols) => new FakeSocket(url, protocols) as unknown as WebSocket,
      dispatch: () => {},
    }
    let restartHandler: () => void = () => {}
    const stop = startBackendEventStream(deps)
    await flush()
    expect(resolvers).toHaveLength(1)

    // Restart while the first lookup is still pending.
    restartHandler()
    await flush()
    expect(resolvers).toHaveLength(2)

    resolvers[1]!({ port: 4200, token: 'new' })
    await flush()
    resolvers[0]!({ port: 4100, token: 'stale' })
    await flush()

    expect(FakeSocket.instances).toHaveLength(1)
    expect(FakeSocket.instances[0]!.url).toBe('ws://127.0.0.1:4200/events')
    stop()
  })
})

