import { useState } from 'react'
import { createPortal } from 'react-dom'
import { Settings } from 'lucide-react'
import { Dialog } from './Dialog'
import { StorageStatus } from './StorageStatus'
import { getThemePreference, setThemePreference, type ThemePreference } from '../lib/theme'

/** A gear button opening app settings: appearance, and storage cleanup and backup. */
export function SettingsMenu({ className = 'icon-btn' }: { className?: string }) {
  const [open, setOpen] = useState(false)
  const [theme, setTheme] = useState<ThemePreference>(getThemePreference)
  return (
    <>
      <button type="button" className={className} onClick={() => setOpen(true)} title="Settings" aria-label="Settings">
        <Settings size={14} aria-hidden />
      </button>
      {/* Portalled: the gear sits in a header whose stacking context would let later panels paint over the dialog. */}
      {open && createPortal(<Dialog open={open} onClose={() => setOpen(false)} title="Settings" className="w-full max-w-md p-4">
        <div className="mt-3 space-y-5">
          <section className="space-y-2">
            <h3 className="section-label">Appearance</h3>
            <label className="flex items-center justify-between gap-3">
              <span className="field-label">Theme</span>
              <select
                className="field-input w-40 py-1"
                value={theme}
                onChange={(e) => { const next = e.target.value as ThemePreference; setTheme(next); setThemePreference(next) }}
              >
                <option value="dark">Dark</option>
                <option value="light">Light</option>
                <option value="system">Match system</option>
              </select>
            </label>
          </section>
          <section className="space-y-2">
            <h3 className="section-label">Storage</h3>
            <StorageStatus />
          </section>
          <div className="flex justify-end">
            <button type="button" className="btn-ghost border border-surface-border px-3 py-1 text-xs" onClick={() => setOpen(false)}>Close</button>
          </div>
        </div>
      </Dialog>, document.body)}
    </>
  )
}
