import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'

interface LayoutProps {
  left?: ReactNode
  center: ReactNode
  right?: ReactNode
  bottom?: ReactNode
  topBar: ReactNode
  /** Storage key for persisting the left panel width. */
  leftPanelKey?: string
}

const LEFT_MIN = 160
const LEFT_MAX = 480
const LEFT_DEFAULT = 256

function clamp(val: number, min: number, max: number) {
  return Math.max(min, Math.min(max, val))
}

/**
 * Main workbench layout with a drag-to-resize left panel.
 *
 * ┌─────────────────────────────────────────────────────┐
 * │  topBar                                             │
 * ├──────────┬──────────────────────────┬───────────────┤
 * │  left    │  center                  │  right        │
 * │  panel   │  main content area       │  inspector    │
 * ├──────────┴──────────────────────────┴───────────────┤
 * │  bottom (jobs / logs)                               │
 * └─────────────────────────────────────────────────────┘
 */
export function Layout({ topBar, left, center, right, bottom, leftPanelKey = 'layout-left-width' }: LayoutProps) {
  const [leftWidth, setLeftWidth] = useState<number>(() => {
    try {
      const stored = localStorage.getItem(leftPanelKey)
      return stored ? clamp(Number(stored), LEFT_MIN, LEFT_MAX) : LEFT_DEFAULT
    } catch {
      return LEFT_DEFAULT
    }
  })
  const dragging = useRef(false)
  const startX = useRef(0)
  const startWidth = useRef(leftWidth)

  const onMouseMove = useCallback((e: MouseEvent) => {
    if (!dragging.current) return
    const delta = e.clientX - startX.current
    const next = clamp(startWidth.current + delta, LEFT_MIN, LEFT_MAX)
    setLeftWidth(next)
  }, [])

  const onMouseUp = useCallback(() => {
    if (!dragging.current) return
    dragging.current = false
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    setLeftWidth((w) => {
      try { localStorage.setItem(leftPanelKey, String(w)) } catch { /* ignore */ }
      return w
    })
  }, [leftPanelKey])

  useEffect(() => {
    window.addEventListener('mousemove', onMouseMove)
    window.addEventListener('mouseup', onMouseUp)
    return () => {
      window.removeEventListener('mousemove', onMouseMove)
      window.removeEventListener('mouseup', onMouseUp)
    }
  }, [onMouseMove, onMouseUp])

  function startDrag(e: React.MouseEvent) {
    e.preventDefault()
    dragging.current = true
    startX.current = e.clientX
    startWidth.current = leftWidth
    document.body.style.cursor = 'col-resize'
    document.body.style.userSelect = 'none'
  }

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      {/* Top bar */}
      <header className="flex-none h-14 flex items-center px-4 border-b border-surface-border bg-surface-raised/95 backdrop-blur-sm shadow-sm shadow-black/25 z-20">
        {topBar}
      </header>

      {/* Main area */}
      <div className="flex flex-1 overflow-hidden">
        {/* Left panel */}
        {left && (
          <>
            <aside
              className="flex-none border-r border-surface-border overflow-y-auto bg-gradient-to-b from-surface-raised/50 to-surface/30"
              style={{ width: leftWidth, minWidth: leftWidth }}
            >
              {left}
            </aside>
            {/* Drag handle */}
            <div
              className="flex-none w-1 group cursor-col-resize hover:bg-brand/40 active:bg-brand/60 transition-colors z-10 relative"
              onMouseDown={startDrag}
              title="Drag to resize panel"
              aria-hidden
            >
              <div className="absolute inset-y-0 -left-1 -right-1" />
            </div>
          </>
        )}

        {/* Center content */}
        <main className="flex-1 overflow-auto bg-surface min-w-0">
          {center}
        </main>

        {/* Right inspector */}
        {right && (
          <aside className="flex-none w-72 border-l border-surface-border overflow-y-auto bg-surface-raised/40">
            {right}
          </aside>
        )}
      </div>

      {/* Bottom panel */}
      {bottom && (
        <footer className="flex-none border-t border-surface-border overflow-hidden bg-surface-raised/95">
          {bottom}
        </footer>
      )}
    </div>
  )
}
