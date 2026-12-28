// Renders the banner's message and tone helpers with renderToStaticMarkup. Effects and
// the module-level event status do not run during SSR, so the live-state checks use the
// rendered content and the tone helper directly.
import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { BackendStatusBanner, BackendStatusMessage, bannerTone } from '../BackendStatusBanner'

describe('BackendStatusMessage', () => {
  it('announces a restart', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'restarting', detail: 'Some(1)' }} />)).toContain('restarting')
  })
  it('explains a permanent failure', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'failed', detail: 'stopped 3 times' }} />)).toContain('stopped 3 times')
  })
  it('says live updates are off without an attempt count, with an enabled Reconnect button', () => {
    const markup = renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'events', status: 'stopped' }} />)
    expect(markup).toContain('Live updates are off. Run log messages and automation notices may not appear.')
    expect(markup).not.toMatch(/attempts/)
    expect(markup).toContain('>Reconnect</button>')
    expect(markup).toContain('aria-disabled="false"')
  })
  it('shows Reconnecting with the button kept mounted and aria-disabled while an attempt runs', () => {
    const markup = renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'events', status: 'reconnecting' }} />)
    expect(markup).toContain('Reconnecting…')
    expect(markup).toContain('<button')
    expect(markup).toContain('aria-disabled="true"')
    expect(markup).not.toContain(' disabled=""')
  })
})

describe('bannerTone', () => {
  it('uses warning tone for lost live updates and danger only for a failed shell', () => {
    expect(bannerTone({ kind: 'events', status: 'stopped' })).toContain('bg-warning/15')
    expect(bannerTone({ kind: 'events', status: 'stopped' })).not.toContain('danger')
    expect(bannerTone({ kind: 'failed', detail: 'x' })).toContain('bg-danger/15')
  })
})

describe('BackendStatusBanner', () => {
  it('keeps the role="status" container mounted with no content while healthy', () => {
    const markup = renderToStaticMarkup(<BackendStatusBanner />)
    expect(markup).toContain('role="status"')
    expect(markup).not.toContain('Live updates')
  })
})
