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

interface Session {
  tabs: Tab[]
  activeTabId: string | null
}

interface TabState {
  /** Project whose tabs are shown. */
  projectId: string | null
  tabs: Tab[]
  activeTabId: string | null
  /** Saved tab sessions of other projects, restored when switching back. */
  sessions: Record<string, Session>
  /** Tabs with unsaved edits (not persisted). */
  dirty: Record<string, boolean>
  /** Show a project's tabs, keeping the current project's tabs for later. */
  switchProject: (projectId: string) => void
  /** Open a tab (or focus it if already open). */
  openTab: (tab: Tab) => void
  closeTab: (id: string) => void
  setActiveTab: (id: string) => void
  updateTabTitle: (id: string, title: string) => void
  setDirty: (id: string, dirty: boolean) => void
  /** Drop tabs whose resource no longer exists. */
  pruneTabs: (keep: (tab: Tab) => boolean) => void
  closeAll: () => void
}

export const useTabStore = create<TabState>()(
  persist(
    (set) => ({
      projectId: null,
      tabs: [],
      activeTabId: null,
      sessions: {},
      dirty: {},
      switchProject: (projectId) =>
        set((s) => {
          if (s.projectId === projectId) return {}
          const sessions = { ...s.sessions }
          if (s.projectId) sessions[s.projectId] = { tabs: s.tabs, activeTabId: s.activeTabId }
          const restored = sessions[projectId] ?? { tabs: [], activeTabId: null }
          delete sessions[projectId]
          return { projectId, tabs: restored.tabs, activeTabId: restored.activeTabId, sessions, dirty: {} }
        }),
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
          const dirty = { ...s.dirty }
          delete dirty[id]
          return { tabs: remaining, activeTabId: nextActive, dirty }
        }),
      setActiveTab: (id) => set({ activeTabId: id }),
      updateTabTitle: (id, title) =>
        set((s) => ({
          tabs: s.tabs.map((t) => (t.id === id ? { ...t, title } : t)),
        })),
      setDirty: (id, dirty) =>
        set((s) => (Boolean(s.dirty[id]) === dirty ? {} : { dirty: { ...s.dirty, [id]: dirty } })),
      pruneTabs: (keep) =>
        set((s) => {
          const tabs = s.tabs.filter(keep)
          if (tabs.length === s.tabs.length) return {}
          const activeTabId = tabs.some((t) => t.id === s.activeTabId) ? s.activeTabId : tabs[0]?.id ?? null
          return { tabs, activeTabId }
        }),
      closeAll: () => set({ tabs: [], activeTabId: null, dirty: {} }),
    }),
    {
      name: 'datamancer-tabs',
      version: 2,
      // Persist tab lists only — not actions or unsaved-edit flags.
      partialize: (state) => ({
        projectId: state.projectId,
        tabs: state.tabs,
        activeTabId: state.activeTabId,
        sessions: state.sessions,
      }),
      // Persisted tabs from any other version are discarded, not upgraded.
      migrate: () => ({ projectId: null, tabs: [], activeTabId: null, sessions: {} }),
    },
  ),
)
