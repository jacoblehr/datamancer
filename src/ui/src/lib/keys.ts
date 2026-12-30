/**
 * Whether a key event is Tab. WebKitGTK (the Linux desktop webview) reports
 * Shift+Tab as "Unidentified", so the physical key is checked for that case.
 */
export function isTabKey(e: KeyboardEvent): boolean {
  return e.key === 'Tab' || (e.key === 'Unidentified' && (e.code === 'Tab' || e.keyCode === 9))
}
