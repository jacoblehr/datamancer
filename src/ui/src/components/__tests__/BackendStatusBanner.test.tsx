import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { BackendStatusMessage } from '../BackendStatusBanner'

describe('BackendStatusMessage', () => {
  it('announces a restart', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'restarting', detail: 'Some(1)' }} />)).toContain('restarting')
  })
  it('explains a permanent failure', () => {
    expect(renderToStaticMarkup(<BackendStatusMessage state={{ kind: 'failed', detail: 'stopped 3 times' }} />)).toContain('stopped 3 times')
  })
})
