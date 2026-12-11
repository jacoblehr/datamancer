import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vitest'
import { ProfileScopeNotice } from '../ProfileScopeNotice'

describe('ProfileScopeNotice', () => {
  it('does not label full or legacy profiles as sampled', () => {
    expect(renderToStaticMarkup(<ProfileScopeNotice />)).toBe('')
    expect(renderToStaticMarkup(<ProfileScopeNotice sampled={false} sampleRows={3} totalRows={3} />)).toBe('')
  })

  it('discloses first-N scope for all reported statistics and issues', () => {
    const html = renderToStaticMarkup(<ProfileScopeNotice sampled sampleRows={1000} totalRows={50001} />)
    expect(html).toContain('Sample-based profile:')
    expect(html).toContain('1,000')
    expect(html).toContain('50,001')
    expect(html).toContain('not the full file')
    expect(html).toContain('may not be representative')
  })
})
