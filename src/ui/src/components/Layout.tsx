import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'

interface LayoutProps {
  left?: ReactNode
  center: ReactNode
  right?: ReactNode
  bottom?: ReactNode
  topBar: ReactNode
  /** Storage key for persisting the left panel width. */
  leftPanelKey?: string
  /** Storage key for persisting the right panel width. */
  rightPanelKey?: string
  /** Storage key for persisting the bottom panel height. */
  bottomPanelKey?: string
}

const LEFT_MIN = 160
const LEFT_MAX = 480
const LEFT_DEFAULT = 256

const RIGHT_MIN = 180
const RIGHT_MAX = 600
const RIGHT_DEFAULT = 288

const BOTTOM_MIN = 80
const BOTTOM_MAX = 500
const BOTTOM_DEFAULT = 200

function clamp(val: number, min: number, max: number) {
  return Math.max(min, Math.min(max, val))
}

type DragTarget = 'left' | 'right' | 'bottom' | null

/**
 * Main workbench layout with drag-to-resize left, right, and bottom panels.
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
export function Layout({
  topBar,
  left,
  center,
  right,
  bottom,
  leftPanelKey = 'layout-left-width',
  rightPanelKey = 'layout-right-width',
  bottomPanelKey = 'layout-bottom-height',
}: LayoutProps) {
  const [leftWidth, setLeftWidth] = useState<number>(() => {
    try {
      const stored = localStorage.getItem(leftPanelKey)
      return stored ? clamp(Number(stored), LEFT_MIN, LEFT_MAX) : LEFT_DEFAULT
    } catch { return LEFT_DEFAULT }
  })
  const [rightWidth, setRightWidth] = useState<number>(() => {
    try {
      const stored = localStorage.getItem(rightPanelKey)
      return stored ? clamp(Number(stored), RIGHT_MIN, RIGHT_MAX) : RIGHT_DEFAULT
    } catch { return RIGHT_DEFAULT }
  })
  const [bottomHeight, setBottomHeight] = useState<number>(() => {
    try {
      const stored = localStorage.getItem(bottomPanelKey)
      return stored ? clamp(Number(stored), BOTTOM_MIN, BOTTOM_MAX) : BOTTOM_DEFAULT
    } catch { return BOTTOM_DEFAULT }
  })

  const dragging = useRef<DragTarget>(null)
  const startX = useRef(0)
  const startY = useRef(0)
  const startLeft = useRef(leftWidth)
  const startRight = useRef(rightWidth)
  const startBottom = useRef(bottomHeight)

  const onMouseMove = useCallback((e: MouseEvent) => {
    if (!dragging.current) return
    if (dragging.current === 'left') {
      const delta = e.clientX - startX.current
      setLeftWidth(clamp(startLeft.current + delta, LEFT_MIN, LEFT_MAX))
    } else if (dragging.current === 'right') {
      const delta = startX.current - e.clientX
      setRightWidth(clamp(startRight.current + delta, RIGHT_MIN, RIGHT_MAX))
    } else if (dragging.current === 'bottom') {
      const delta = startY.current - e.clientY
      setBottomHeight(clamp(startBottom.current + delta, BOTTOM_MIN, BOTTOM_MAX))
    }
  }, [])

  const onMouseUp = useCallback(() => {
    if (!dragging.current) return
    const target = dragging.current
    dragging.current = null
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    if (target === 'left') {
      setLeftWidth((w) => { try { localStorage.setItem(leftPanelKey, String(w)) } catch { /**/ } return w })
    } else if (target === 'right') {
      setRightWidth((w) => { try { localStorage.setItem(rightPanelKey, String(w)) } catch { /**/ } return w })
    } else if (target === 'bottom') {
      setBottomHeight((h) => { try { localStorage.setItem(bottomPanelKey, String(h)) } catch { /**/ } return h })
    }
  }, [leftPanelKey, rightPanelKey, bottomPanelKey])

  useEffect(() => {
    window.addEventListener('mousemove', onMouseMove)
    window.addEventListener('mouseup', onMouseUp)
    return () => {
      window.removeEventListener('mousemove', onMouseMove)
      window.removeEventListener('mouseup', onMouseUp)
      if (dragging.current) {
        document.body.style.cursor = ''
        document.body.style.userSelect = ''
        dragging.current = null
      }
    }
  }, [onMouseMove, onMouseUp])

  function startDragLeft(e: React.MouseEvent) {
    e.preventDefault()
    dragging.current = 'left'
    startX.current = e.clientX
    startLeft.current = leftWidth
    document.body.style.cursor = 'col-resize'
    document.body.style.userSelect = 'none'
  }

  function startDragRight(e: React.MouseEvent) {
    e.preventDefault()
    dragging.current = 'right'
    startX.current = e.clientX
    startRight.current = rightWidth
    document.body.style.cursor = 'col-resize'
    document.body.style.userSelect = 'none'
  }

  function startDragBottom(e: React.MouseEvent) {
    e.preventDefault()
    dragging.current = 'bottom'
    startY.current = e.clientY
    startBottom.current = bottomHeight
    document.body.style.cursor = 'row-resize'
    document.body.style.userSelect = 'none'
  }

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      {/* Top bar */}
      <header className="flex-none h-14 flex items-center px-4 border-b border-surface-border bg-surface-raised/95 backdrop-blur-sm shadow-sm shadow-black/25 z-20">
        {topBar}
      </header>

      {/* Main area */}
      <div className="flex flex-1 overflow-hidden min-h-0">
        {/* Left panel */}
        {left && (
          <>
            <aside
              className="flex-none border-r border-surface-border overflow-y-auto bg-gradient-to-b from-surface-raised/50 to-surface/30"
              style={{ width: leftWidth, minWidth: leftWidth }}
            >
              {left}
            </aside>
            {/* Left drag handle */}
            <div
              className="flex-none w-1 cursor-col-resize hover:bg-brand/40 active:bg-brand/60 transition-colors z-10 relative"
              onMouseDown={startDragLeft}
              title="Drag to resize"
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
          <>
            {/* Right drag handle */}
            <div
              className="flex-none w-1 cursor-col-resize hover:bg-brand/40 active:bg-brand/60 transition-colors z-10 relative"
              onMouseDown={startDragRight}
              title="Drag to resize"
              aria-hidden
            >
              <div className="absolute inset-y-0 -left-1 -right-1" />
            </div>
            <aside
              className="flex-none border-l border-surface-border overflow-y-auto bg-surface-raised/40"
              style={{ width: rightWidth, minWidth: rightWidth }}
            >
              {right}
            </aside>
          </>
        )}
      </div>

      {/* Bottom panel */}
      {bottom && (
        <>
          {/* Bottom drag handle */}
          <div
            className="flex-none h-1 cursor-row-resize hover:bg-brand/40 active:bg-brand/60 transition-colors z-10 relative border-t border-surface-border"
            onMouseDown={startDragBottom}
            title="Drag to resize"
            aria-hidden
          >
            <div className="absolute -top-1 -bottom-1 inset-x-0" />
          </div>
          <footer
            className="flex-none overflow-hidden bg-surface-raised/95"
            style={{ height: bottomHeight, minHeight: bottomHeight }}
          >
            {bottom}
          </footer>
        </>
      )}
    </div>
  )
}
