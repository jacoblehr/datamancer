import type { ReactNode } from 'react'
import { useResizable } from '../hooks/useResizable'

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
}: LayoutProps) {
  const leftPanel = useResizable({ storageKey: leftPanelKey, initial: 300, min: 220, max: 480, axis: 'x', label: 'Resize left panel' })
  const rightPanel = useResizable({ storageKey: rightPanelKey, initial: 380, min: 280, max: 640, axis: 'x', direction: -1, label: 'Resize right panel' })
  const bottomPanel = useResizable({ storageKey: bottomPanelKey, initial: 200, min: 80, max: 500, axis: 'y', direction: -1, label: 'Resize bottom panel' })

  return (
    <div className="h-full flex flex-col overflow-hidden bg-surface">
      <header className="z-20 flex-none border-b border-surface-border bg-surface-raised/60">
        <div className="flex h-11 items-center px-3">{topBar}</div>
        {topBarDetail}
      </header>

      <div className="flex flex-1 overflow-hidden min-h-0">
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

        <main className="flex-1 overflow-auto bg-surface min-w-0">
          {center}
        </main>

        {right && (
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
  )
}
