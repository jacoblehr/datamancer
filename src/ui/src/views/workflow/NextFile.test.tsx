import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { NextFileButton, nextFileNote } from './NextFile'

describe('NextFileButton', () => {
  it('stays focusable while a run is active, described by the run status', () => {
    const markup = renderToStaticMarkup(<NextFileButton busy describedBy="run-status" onChoose={() => {}} />)
    expect(markup).toContain('aria-disabled="true"')
    expect(markup).toContain('aria-describedby="run-status"')
    expect(markup).not.toContain('disabled=""')
  })
})

describe('nextFileNote', () => {
  it('says nothing, the selection, or the failure ahead of it', () => {
    expect(nextFileNote(null, null)).toBeNull()
    expect(renderToStaticMarkup(nextFileNote('may.csv', null)!)).toContain('title="may.csv is selected. Not run yet."')
    const failed = renderToStaticMarkup(nextFileNote('may.csv', { message: 'Couldn’t open june.csv.', details: 'raw' })!)
    expect(failed).toContain('Couldn’t open june.csv.')
    expect(failed).not.toContain('may.csv is selected')
  })
})
