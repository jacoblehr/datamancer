import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import type { AutomationJob } from '../../types'
import { AutomationActivity } from './AutomationActivity'

const job = (state: AutomationJob['state']): AutomationJob => ({
  id: state,
  state,
  attempts: 1,
  event: { status: state, at: '2025-01-01T00:00:00Z', file: `${state}.csv` },
})

const renderJobs = (jobs: AutomationJob[], busy = false) => renderToStaticMarkup(
  <AutomationActivity jobs={jobs} busy={busy} onJobAction={() => {}} />,
)

describe('AutomationActivity', () => {
  it('omits retry controls for queued and running jobs', () => {
    const html = renderJobs([job('queued'), job('running')])
    expect(html).toContain('Waiting')
    expect(html).toContain('Running')
    expect(html).not.toContain('<button')
  })

  it('renders completed job actions and disables them during a mutation', () => {
    const html = renderJobs([job('needs_review'), job('succeeded'), job('interrupted')], true)
    expect(html).toContain('Review mapping')
    expect(html).toContain('Replay')
    expect(html).toContain('Retry')
    expect(html.match(/aria-disabled="true"/g)).toHaveLength(3)
  })
})
