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
      <header className="flex-none h-12 flex items-center px-4 border-b border-surface-border bg-surface-raised">
        {topBar}
      </header>

      {/* Main area */}
      <div className="flex flex-1 overflow-hidden">
        {/* Left panel */}
        {left && (
          <aside className="flex-none w-56 border-r border-surface-border overflow-y-auto">
            {left}
          </aside>
        )}

        {/* Center content */}
        <main className="flex-1 overflow-auto">
          {center}
        </main>

        {/* Right inspector */}
        {right && (
          <aside className="flex-none w-64 border-l border-surface-border overflow-y-auto">
            {right}
          </aside>
        )}
      </div>

      {/* Bottom panel */}
      {bottom && (
        <footer className="flex-none h-40 border-t border-surface-border overflow-y-auto bg-surface-raised">
          {bottom}
        </footer>
      )}
    </div>
  )
}
