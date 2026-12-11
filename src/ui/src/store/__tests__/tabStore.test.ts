import { beforeEach, describe, expect, it } from 'vitest'
import { useTabStore } from '../tabStore'

const tab = (id: string) => ({ id, type: 'workflow' as const, resourceId: id, title: id })

describe('tabStore', () => {
  beforeEach(() => {
    useTabStore.setState({ projectId: null, tabs: [], activeTabId: null, sessions: {}, dirty: {} })
  })

  it('keeps each project its own tabs', () => {
    const s = useTabStore.getState()
    s.switchProject('a')
    s.openTab(tab('a1'))
    s.openTab(tab('a2'))
    s.setActiveTab('a1')
    useTabStore.getState().switchProject('b')
    expect(useTabStore.getState().tabs).toEqual([])
    useTabStore.getState().openTab(tab('b1'))
    useTabStore.getState().switchProject('a')
    const restored = useTabStore.getState()
    expect(restored.tabs.map((t) => t.id)).toEqual(['a1', 'a2'])
    expect(restored.activeTabId).toBe('a1')
    expect(restored.sessions.b.tabs.map((t) => t.id)).toEqual(['b1'])
  })

  it('reopening the same project keeps its tabs', () => {
    useTabStore.getState().switchProject('a')
    useTabStore.getState().openTab(tab('a1'))
    useTabStore.getState().switchProject('a')
    expect(useTabStore.getState().tabs).toHaveLength(1)
  })

  it('tracks unsaved tabs and prunes missing resources', () => {
    const s = useTabStore.getState()
    s.switchProject('a')
    s.openTab(tab('a1'))
    s.openTab(tab('gone'))
    s.setDirty('a1', true)
    expect(useTabStore.getState().dirty.a1).toBe(true)
    useTabStore.getState().pruneTabs((t) => t.id !== 'gone')
    expect(useTabStore.getState().tabs.map((t) => t.id)).toEqual(['a1'])
    expect(useTabStore.getState().activeTabId).toBe('a1')
    useTabStore.getState().closeTab('a1')
    expect(useTabStore.getState().dirty.a1).toBeUndefined()
  })
})
