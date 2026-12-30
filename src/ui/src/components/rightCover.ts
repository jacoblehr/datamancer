import { createContext } from 'react'

/**
 * For a keyboard selection that moves without moving DOM focus (a grid cell):
 * tells the Layout where it is now, so a floating right panel over it closes.
 */
export const RightCoverContext = createContext<(selected: HTMLElement) => void>(() => {})
