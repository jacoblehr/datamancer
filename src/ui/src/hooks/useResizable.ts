import { useCallback, useEffect, useRef, useState, type KeyboardEvent, type MouseEvent } from 'react'

interface Options {
  /** localStorage key for the persisted size. */
  storageKey: string
  initial: number
  min: number
  max: number
  /** 'x' resizes width (vertical handle), 'y' resizes height (horizontal handle). */
  axis: 'x' | 'y'
  /** +1 when dragging right/down grows the panel, -1 when it shrinks it. */
  direction?: 1 | -1
  /** Accessible name of the handle, e.g. "Resize steps panel". */
  label: string
}

const STEP = 16

function clamp(value: number, min: number, max: number) {
  return Math.max(min, Math.min(max, value))
}

function readStored(key: string, fallback: number, min: number, max: number) {
  try {
    const stored = Number(localStorage.getItem(key))
    return stored ? clamp(stored, min, max) : fallback
  } catch {
    return fallback
  }
}

function store(key: string, value: number) {
  try { localStorage.setItem(key, String(value)) } catch { /* size is only a preference */ }
}

/**
 * A resizable panel size with a drag-and-keyboard handle: arrow keys move by
 * 16px, Home/End jump to the limits, and the size persists per storage key.
 */
export function useResizable({ storageKey, initial, min, max, axis, direction = 1, label }: Options) {
  const [size, setSize] = useState(() => readStored(storageKey, initial, min, max))
  const drag = useRef<{ start: number; size: number } | null>(null)
  const sizeRef = useRef(size)
  sizeRef.current = size

  const stopDragging = useCallback(() => {
    if (!drag.current) return
    drag.current = null
    document.body.style.cursor = ''
    document.body.style.userSelect = ''
    store(storageKey, sizeRef.current)
  }, [storageKey])

  useEffect(() => {
    function onMove(e: globalThis.MouseEvent) {
      if (!drag.current) return
      const delta = (axis === 'x' ? e.clientX : e.clientY) - drag.current.start
      setSize(clamp(drag.current.size + delta * direction, min, max))
    }
    window.addEventListener('mousemove', onMove)
    window.addEventListener('mouseup', stopDragging)
    return () => {
      window.removeEventListener('mousemove', onMove)
      window.removeEventListener('mouseup', stopDragging)
      stopDragging()
    }
  }, [axis, direction, min, max, stopDragging])

  const onMouseDown = useCallback((e: MouseEvent) => {
    e.preventDefault()
    drag.current = { start: axis === 'x' ? e.clientX : e.clientY, size: sizeRef.current }
    document.body.style.cursor = axis === 'x' ? 'col-resize' : 'row-resize'
    document.body.style.userSelect = 'none'
  }, [axis])

  const onKeyDown = useCallback((e: KeyboardEvent) => {
    const grow = axis === 'x' ? (direction === 1 ? 'ArrowRight' : 'ArrowLeft') : (direction === 1 ? 'ArrowDown' : 'ArrowUp')
    const shrink = axis === 'x' ? (direction === 1 ? 'ArrowLeft' : 'ArrowRight') : (direction === 1 ? 'ArrowUp' : 'ArrowDown')
    let next: number | null = null
    if (e.key === grow) next = sizeRef.current + STEP
    else if (e.key === shrink) next = sizeRef.current - STEP
    else if (e.key === 'Home') next = min
    else if (e.key === 'End') next = max
    if (next === null) return
    e.preventDefault()
    const clamped = clamp(next, min, max)
    setSize(clamped)
    store(storageKey, clamped)
  }, [axis, direction, min, max, storageKey])

  const handleProps = {
    role: 'separator' as const,
    'aria-orientation': (axis === 'x' ? 'vertical' : 'horizontal') as 'vertical' | 'horizontal',
    'aria-label': label,
    'aria-valuenow': size,
    'aria-valuemin': min,
    'aria-valuemax': max,
    tabIndex: 0,
    onMouseDown,
    onKeyDown,
  }
  return { size, handleProps }
}
