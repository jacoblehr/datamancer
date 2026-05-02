import type { ReactNode } from 'react'

interface LayoutProps {
  left?: ReactNode
  center: ReactNode
  right?: ReactNode
  bottom?: ReactNode
  topBar: ReactNode
}

/**
 * Main workbench layout.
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
export function Layout({ topBar, left, center, right, bottom }: LayoutProps) {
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
          <aside className="flex-none w-64 border-r border-surface-border overflow-y-auto bg-gradient-to-b from-surface-raised/50 to-surface/30">
            {left}
          </aside>
        )}

        {/* Center content */}
        <main className="flex-1 overflow-auto bg-surface">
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
