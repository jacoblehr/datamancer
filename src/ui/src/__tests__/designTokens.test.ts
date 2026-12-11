/// <reference types="vite/client" />
import { describe, expect, it } from 'vitest'

const files = Object.entries(
  import.meta.glob(['../**/*.{ts,tsx,css}', '!../**/__tests__/**', '!../**/*.test.ts'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>,
).map(([path, text]) => ({ path: path.replace(/^\.\.\//, ''), text }))

/** Design-system rules that keep text legible (see docs/DESIGN-AUDIT.md, UX-18/19). */
describe('design tokens', () => {
  it('scans the UI sources', () => {
    expect(files.some((f) => f.path === 'views/WorkflowView.tsx')).toBe(true)
  })

  it('uses no low-contrast grey for text', () => {
    const offenders = files.filter((f) => /(?<![\w-])(?:[a-z-]+:)*text-gray-(600|700|800)(?![\w/])/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })

  it('only uses component classes that exist', () => {
    const offenders = files.filter((f) => /className=["'`]input\b/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })
})
