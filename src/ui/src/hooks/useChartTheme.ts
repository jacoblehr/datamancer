/**
 * useChartTheme — chart colours read from the theme's CSS variables.
 *
 * Recharts draws SVG with presentation attributes, where `var(--x)` is not
 * reliably supported across the desktop webviews, so the palette is resolved
 * in JS and re-read whenever the document theme changes.
 */
import { useSyncExternalStore } from 'react'

export interface ChartTheme {
  /** Tooltip and popover background. */
  surface: string
  border: string
  grid: string
  /** Axis ticks and secondary labels (meets AA on the surface). */
  axis: string
  /** Primary label text. */
  label: string
  brand: string
  brandHover: string
  info: string
  warning: string
  success: string
  danger: string
  /** A second series colour, distinct from brand and info. */
  accent: string
  tick: { fontSize: number; fill: string }
  tooltip: {
    contentStyle: { backgroundColor: string; border: string; fontSize: number; borderRadius: number }
    labelStyle: { color: string }
    itemStyle: { color: string }
  }
}

/** Smallest chart text, matching the UI's 11px minimum. */
export const CHART_FONT_SIZE = 11

/** `rgb(r g b)` with an alpha channel, e.g. for tinted chip backgrounds. */
export function withAlpha(color: string, alpha: number): string {
  return color.startsWith('rgb(') ? color.replace(/\)$/, ` / ${alpha})`) : color
}

const VARS = {
  surface: '--surface-raised',
  border: '--surface-border',
  grid: '--surface-border',
  axis: '--gray-400',
  label: '--gray-300',
  brand: '--brand',
  brandHover: '--brand-hover',
  info: '--info',
  warning: '--warning',
  success: '--success',
  danger: '--danger',
  accent: '--chart-accent',
} as const

type Colors = Record<keyof typeof VARS, string>

function readTheme(): ChartTheme {
  const style = typeof document === 'undefined' ? null : getComputedStyle(document.documentElement)
  const colors = {} as Colors
  for (const [key, name] of Object.entries(VARS) as [keyof Colors, string][]) {
    const rgb = style?.getPropertyValue(name).trim()
    colors[key] = rgb ? `rgb(${rgb})` : 'currentColor'
  }
  return {
    ...colors,
    tick: { fontSize: CHART_FONT_SIZE, fill: colors.axis },
    tooltip: {
      contentStyle: { backgroundColor: colors.surface, border: `1px solid ${colors.border}`, fontSize: CHART_FONT_SIZE, borderRadius: 6 },
      labelStyle: { color: colors.label },
      itemStyle: { color: colors.brandHover },
    },
  }
}

let current: ChartTheme | null = null
const listeners = new Set<() => void>()
let observer: MutationObserver | null = null

function subscribe(listener: () => void) {
  listeners.add(listener)
  if (!observer && typeof MutationObserver !== 'undefined') {
    // applyTheme() toggles data-theme on <html>, including for "Match system".
    observer = new MutationObserver(() => {
      current = readTheme()
      listeners.forEach((l) => l())
    })
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
  }
  return () => {
    listeners.delete(listener)
    if (listeners.size === 0) {
      observer?.disconnect()
      observer = null
      current = null
    }
  }
}

function getSnapshot(): ChartTheme {
  current ??= readTheme()
  return current
}

export function useChartTheme(): ChartTheme {
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot)
}
