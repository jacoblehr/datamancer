import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useResizable } from '../hooks/useResizable'

/** The centre keeps at least this width; a right panel that would squeeze it floats over it instead. */
const MIN_CENTER_WIDTH = 480

/**
 * Whether the right panel floats over the centre, and its width: docked, it
 * would leave the centre narrower than MIN_CENTER_WIDTH.
 */
function useFloatingRight(hasRight: boolean, leftWidth: number, rightSize: number) {
  const bodyRef = useRef<HTMLDivElement>(null)
  const [bodyWidth, setBodyWidth] = useState<number | null>(null)
  useEffect(() => {
    const body = bodyRef.current
    if (!body || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(([entry]) => setBodyWidth(entry.contentRect.width))
    observer.observe(body)
    return () => observer.disconnect()
  }, [])
  if (!hasRight || bodyWidth === null) return { bodyRef, floatRight: false, rightWidth: rightSize }
  const floatRight = bodyWidth - leftWidth - rightSize - 4 < MIN_CENTER_WIDTH
  const rightWidth = floatRight ? Math.min(rightSize, Math.max(280, bodyWidth - leftWidth - 48)) : rightSize
  return { bodyRef, floatRight, rightWidth }
}
import { RightCoverContext } from './rightCover'

interface LayoutProps {
  left?: ReactNode
  center: ReactNode
  right?: ReactNode
  bottom?: ReactNode
  topBar: ReactNode
  topBarDetail?: ReactNode
  /** Storage key for persisting the left panel width. */
  leftPanelKey?: string
  /** Storage key for persisting the right panel width. */
  rightPanelKey?: string
  /** Storage key for persisting the bottom panel height. */
  bottomPanelKey?: string
  /** Size the bottom panel to its content instead of a resizable height. */
  bottomAuto?: boolean
  /** Close the right panel: keyboard focus moved to a control it floats over (WCAG 2.4.11). */
  onRightCovers?: () => void
}

const HANDLE = 'relative z-10 flex-none transition-colors hover:bg-brand/40 focus-visible:bg-brand/60 active:bg-brand/60 focus-visible:outline-none'

/**
 * Workbench layout: a top bar over resizable left, centre and right panels,
 * with an optional bottom panel. Handles drag with the mouse or move with the
 * arrow keys when focused.
 *
 * ┌─────────────────────────────────────────────────────┐
 * │  topBar                                             │
 * ├──────────┬──────────────────────────┬───────────────┤
 * │  left    │  center                  │  right        │
 * ├──────────┴──────────────────────────┴───────────────┤
 * │  bottom                                             │
 * └─────────────────────────────────────────────────────┘
 */
export function Layout({
  topBar,
  topBarDetail,
  left,
  center,
  right,
  bottom,
  leftPanelKey = 'layout-left-width',
  rightPanelKey = 'layout-right-width',
  bottomPanelKey = 'layout-bottom-height',
  bottomAuto = false,
  onRightCovers,
}: LayoutProps) {
  const leftPanel = useResizable({ storageKey: leftPanelKey, initial: 300, min: 220, max: 480, axis: 'x', label: 'Resize left panel' })
  const rightPanel = useResizable({ storageKey: rightPanelKey, initial: 380, min: 280, max: 640, axis: 'x', direction: -1, label: 'Resize right panel' })
  const bottomPanel = useResizable({ storageKey: bottomPanelKey, initial: 200, min: 80, max: 500, axis: 'y', direction: -1, label: 'Resize bottom panel' })
  const { bodyRef, floatRight, rightWidth } = useFloatingRight(Boolean(right), left ? leftPanel.size + 4 : 0, rightPanel.size)

  const floatingRef = useRef<HTMLElement>(null)
  function closeIfCovered(target: HTMLElement, holdsFocus: HTMLElement = target) {
    if (!onRightCovers || target.closest('[aria-modal="true"]')) return
    // Checked next frame: focusing scrolls the control into view after the event.
    requestAnimationFrame(() => {
      const panel = floatingRef.current
      if (!panel || document.activeElement !== holdsFocus) return
      const box = target.getBoundingClientRect()
      // Covered when less than 24px (or half of a narrow control) stays in view.
      if (box.width > 0 && box.left + Math.min(box.width / 2, 24) >= panel.getBoundingClientRect().left) onRightCovers()
    })
  }

  return (
    <RightCoverContext.Provider value={(selected) => closeIfCovered(selected, document.activeElement as HTMLElement)}>
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      <header className="z-20 flex-none border-b border-surface-border bg-surface-raised/60">
        <div className="flex h-11 items-center px-3">{topBar}</div>
        {topBarDetail}
      </header>

      <div ref={bodyRef} className="relative flex flex-1 overflow-hidden min-h-0">
        {left && (
          <>
            <aside
              className="flex-none overflow-y-auto border-r border-surface-border bg-surface-raised/30"
              style={{ width: leftPanel.size, minWidth: leftPanel.size }}
            >
              {left}
            </aside>
            <div className={`${HANDLE} w-1 cursor-col-resize`} {...leftPanel.handleProps} />
          </>
        )}

        {/* Before the centre in tab order, so it is reached before a covered control closes it. */}
        {right && floatRight && (
          <aside
            ref={floatingRef}
            className="absolute inset-y-0 right-0 z-30 overflow-y-auto border-l border-surface-border bg-surface-raised shadow-2xl shadow-black/40"
            style={{ width: rightWidth }}
          >
            {right}
          </aside>
        )}
        <main className="flex-1 overflow-auto bg-surface min-w-0" onFocus={(e) => closeIfCovered(e.target)}>
          {center}
        </main>

        {right && !floatRight && (
          <>
            <div className={`${HANDLE} w-1 cursor-col-resize`} {...rightPanel.handleProps} />
            <aside
              className="flex-none overflow-y-auto border-l border-surface-border bg-surface-raised/40"
              style={{ width: rightPanel.size, minWidth: rightPanel.size }}
            >
              {right}
            </aside>
          </>
        )}
      </div>

      {bottom && bottomAuto && <footer className="flex-none">{bottom}</footer>}
      {bottom && !bottomAuto && (
        <>
          <div className={`${HANDLE} h-1 cursor-row-resize border-t border-surface-border`} {...bottomPanel.handleProps} />
          <footer
            className="flex-none overflow-hidden bg-surface-raised/95"
            style={{ height: bottomPanel.size, minHeight: bottomPanel.size }}
          >
            {bottom}
          </footer>
        </>
      )}
    </div>
    </RightCoverContext.Provider>
  )
}
