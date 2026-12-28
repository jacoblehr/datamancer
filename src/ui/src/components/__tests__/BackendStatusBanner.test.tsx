import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { BackendStatusMessage } from '../BackendStatusBanner'
import { MAX_RECONNECT_ATTEMPTS } from '../../hooks/useBackendEvents'

describe('BackendStatusMessage', () => {
  it('announces a restart', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'restarting', detail: 'Some(1)' }} />)).toContain('restarting')
  })
  it('explains a permanent failure', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'failed', detail: 'stopped 3 times' }} />)).toContain('stopped 3 times')
  })
  it('shows stopped live updates with the attempt limit in the failed style', () => {
    const markup = renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'events-stopped' }} />)
    expect(markup).toContain(`${MAX_RECONNECT_ATTEMPTS} reconnect attempts`)
    expect(markup).toContain('bg-danger/15 text-danger')
    expect(markup).toContain('role="status"')
  })
})
