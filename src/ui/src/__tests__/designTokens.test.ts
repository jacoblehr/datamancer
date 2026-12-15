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

  it('uses no text smaller than 11px', () => {
    const offenders = files.filter((f) =>
      /text-\[(?:[0-9]|10)px\]/.test(f.text) || /fontSize:\s*(?:[0-9]|10)\b/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })

  it('takes colours from theme tokens, not hex literals, in components', () => {
    // Hex colours ignore the light theme; charts use hooks/useChartTheme.
    const offenders = files.filter((f) => /\.tsx$/.test(f.path) && /#[0-9a-fA-F]{6}\b/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })

  it('takes colours from theme tokens, not raw Tailwind palettes, in components', () => {
    // Raw palettes (sky-400, purple-500…) ignore the light theme and blur the
    // status colours; greys are themed through CSS variables.
    const raw = /(?<![\w-])(?:[a-z-]+:)*(?:text|bg|border|ring|fill|stroke)-(?:red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}\b/
    const offenders = files.filter((f) => /\.tsx$/.test(f.path) && raw.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })

  it('only uses component classes that exist', () => {
    const offenders = files.filter((f) => /className=["'`]input\b/.test(f.text)).map((f) => f.path)
    expect(offenders).toEqual([])
  })
})
