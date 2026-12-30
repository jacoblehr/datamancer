import { useEffect, useRef, useState } from 'react'
import { focusAffectedOpener } from '../affectedRows'
import type { Issue } from '../../types'

interface Opened {
  issue: Issue
  /** The snapshot and the point in the workflow the rows were opened on. */
  key: string
  /** Captured on open, so the label and the rows always name the same snapshot. */
  label: string
}

/**
 * The affected rows open over a workflow's Profile view.
 *
 * `key` names what Profile shows now, or is null when Profile is not on screen.
 * Rows render only while their key matches, so a change removes them in the same
 * render and a late response has nowhere to land.
 */
export function useProfileEvidence(key: string | null) {
  const [opened, setOpened] = useState<Opened | null>(null)
  const [changed, setChanged] = useState(false)
  const returnTo = useRef<string | null>(null)
  const noticeRef = useRef<HTMLHeadingElement>(null)
  const focusNotice = useRef(false)

  useEffect(() => {
    if (key === null) {
      setOpened(null)
      setChanged(false)
      return
    }
    if (!opened || opened.key === key) return
    setOpened(null)
    // The rows are already gone, so focus that was inside them is on the page.
    // Focus anywhere else means the user made the change there: stay quiet.
    if (document.activeElement && document.activeElement !== document.body) return
    focusNotice.current = true
    setChanged(true)
  }, [key, opened])

  useEffect(() => {
    if (changed && focusNotice.current) {
      focusNotice.current = false
      noticeRef.current?.focus()
    }
  }, [changed])

  useEffect(() => {
    const issueId = returnTo.current
    if (opened || !issueId) return
    returnTo.current = null
    focusAffectedOpener(issueId)
  }, [opened])

  return {
    rows: opened && opened.key === key ? opened : null,
    changed,
    noticeRef,
    open(issue: Issue, label: string) {
      if (key === null) return
      setChanged(false)
      setOpened({ issue, key, label })
    },
    back() {
      returnTo.current = opened?.issue.id ?? null
      setOpened(null)
    },
    /** The user moved elsewhere. */
    dismiss() {
      setOpened(null)
      setChanged(false)
    },
  }
}
