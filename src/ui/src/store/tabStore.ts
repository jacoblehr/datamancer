import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type TabType = 'workflow' | 'dataset'

export interface Tab {
  /** Stable unique ID for this tab. Typically equals resourceId. */
  id: string
  type: TabType
  resourceId: string
  title: string
}

interface TabState {
  tabs: Tab[]
  activeTabId: string | null

  /** Open a tab (or focus it if already open). */
  openTab: (tab: Tab) => void
  closeTab: (id: string) => void
  setActiveTab: (id: string) => void
  updateTabTitle: (id: string, title: string) => void
  closeAll: () => void
}

export const useTabStore = create<TabState>()(
  persist(
    (set) => ({
      tabs: [],
      activeTabId: null,

      openTab: (tab) =>
        set((s) => {
          const existing = s.tabs.find((t) => t.id === tab.id)
          if (existing) {
            // Tab already open — just focus it.
            return { activeTabId: tab.id }
          }
          return { tabs: [...s.tabs, tab], activeTabId: tab.id }
        }),

      closeTab: (id) =>
        set((s) => {
          const idx = s.tabs.findIndex((t) => t.id === id)
          const remaining = s.tabs.filter((t) => t.id !== id)
          let nextActive = s.activeTabId
          if (s.activeTabId === id) {
            // Prefer the tab to the left, then right, then null.
            nextActive = remaining[Math.max(0, idx - 1)]?.id ?? null
          }
          return { tabs: remaining, activeTabId: nextActive }
        }),

      setActiveTab: (id) => set({ activeTabId: id }),

      updateTabTitle: (id, title) =>
        set((s) => ({
          tabs: s.tabs.map((t) => (t.id === id ? { ...t, title } : t)),
        })),

      closeAll: () => set({ tabs: [], activeTabId: null }),
    }),
    {
      name: 'refinery-tabs',
      // Only persist the tab list and active ID — not actions.
      partialize: (state) => ({ tabs: state.tabs, activeTabId: state.activeTabId }),
    },
  ),
)
