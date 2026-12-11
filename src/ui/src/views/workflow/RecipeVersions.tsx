import { useCallback, useEffect, useMemo, useState } from 'react'
import { GitCompare, History, RotateCcw } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { Dialog } from '../../components/Dialog'
import { useToast } from '../../components/ToastProvider'
import { formatRelativeTime } from '../../lib/format'
import { diffStats, lineDiff } from '../../lib/lineDiff'
import type { Workflow, WorkflowVersion } from '../../types'

interface Props {
  workflow: Workflow
  onRestored: (wf: Workflow) => void
}

interface Comparison {
  version: number
  before: string
  after: string
}

/**
 * Every saved version of the recipe: compare any version with the current
 * one as a YAML diff, and restore it (a restore is itself a new version).
 */
export function RecipeVersions({ workflow, onRestored }: Props) {
  const toast = useToast()
  const [versions, setVersions] = useState<WorkflowVersion[]>([])
  const [showAll, setShowAll] = useState(false)
  const [comparison, setComparison] = useState<Comparison | null>(null)
  const [busy, setBusy] = useState(false)

  const load = useCallback(() => {
    workflowApi.listVersions(workflow.id).then(setVersions).catch(() => setVersions([]))
  }, [workflow.id])
  useEffect(load, [load, workflow.version])

  async function compare(version: number) {
    try {
      const [old, current] = await Promise.all([
        workflowApi.versionRecipe(workflow.id, version),
        workflowApi.versionRecipe(workflow.id, workflow.version),
      ])
      setComparison({ version, before: old.recipe, after: current.recipe })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    }
  }

  async function restore(version: number) {
    setBusy(true)
    try {
      const updated = await workflowApi.restoreVersion(workflow.id, version)
      onRestored(updated)
      setComparison(null)
      toast.success(`Restored version ${version} as version ${updated.version}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  const shown = showAll ? versions : versions.slice(0, 6)
  return (
    <section className="space-y-2" aria-labelledby="recipe-versions">
      <h3 id="recipe-versions" className="flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-gray-400">
        <History size={12} aria-hidden /> Versions
      </h3>
      <p className="text-gray-400">Each change to the steps or contract is kept. Compare an old version with this one, or restore it.</p>
      {versions.length === 0 ? (
        <p className="text-gray-400">No saved versions yet.</p>
      ) : (
        <ul className="divide-y divide-surface-border rounded-md border border-surface-border">
          {shown.map((v) => {
            const current = v.version === workflow.version
            return (
              <li key={v.version} className="flex items-center gap-2 px-2 py-1.5">
                <span className="w-9 font-mono text-gray-200">v{v.version}</span>
                <span className="min-w-0 flex-1 truncate text-gray-400" title={new Date(v.savedAt).toLocaleString()}>
                  {formatRelativeTime(v.savedAt)} · {v.stepCount} step{v.stepCount === 1 ? '' : 's'}
                </span>
                {current ? (
                  <span className="text-2xs rounded bg-brand/15 px-1.5 py-0.5 text-brand">current</span>
                ) : (
                  <button type="button" className="btn-ghost px-1.5 py-0.5 text-xs" onClick={() => void compare(v.version)}
                    aria-label={`Compare version ${v.version} with the current version`}>
                    <GitCompare size={12} aria-hidden /> Compare
                  </button>
                )}
              </li>
            )
          })}
        </ul>
      )}
      {versions.length > 6 && (
        <button type="button" className="btn-ghost w-full text-xs" onClick={() => setShowAll((s) => !s)}>
          {showAll ? 'Show fewer' : `Show all ${versions.length} versions`}
        </button>
      )}
      <Dialog
        open={comparison !== null}
        onClose={() => setComparison(null)}
        title={comparison ? `Version ${comparison.version} → current (v${workflow.version})` : 'Compare versions'}
        className="flex max-h-[80vh] w-full max-w-3xl flex-col p-4"
      >
        {comparison && (
          <VersionDiff
            before={comparison.before}
            after={comparison.after}
            busy={busy}
            onRestore={() => void restore(comparison.version)}
            version={comparison.version}
          />
        )}
      </Dialog>
    </section>
  )
}

function VersionDiff({ before, after, version, busy, onRestore }: { before: string; after: string; version: number; busy: boolean; onRestore: () => void }) {
  const lines = useMemo(() => lineDiff(before, after), [before, after])
  const stats = diffStats(lines)
  return (
    <>
      <p className="mb-2 text-xs text-gray-400">
        <span className="text-danger">−{stats.removed}</span> lines only in v{version},{' '}
        <span className="text-success">+{stats.added}</span> lines only in the current recipe.
      </p>
      <pre className="min-h-0 flex-1 overflow-auto rounded-md border border-surface-border bg-surface p-2 font-mono text-xs leading-relaxed">
        {lines.map((line, i) => (
          <div
            key={i}
            className={line.kind === 'added' ? 'bg-success/10 text-success' : line.kind === 'removed' ? 'bg-danger/10 text-danger' : 'text-gray-400'}
          >
            {line.kind === 'added' ? '+ ' : line.kind === 'removed' ? '− ' : '  '}{line.text}
          </div>
        ))}
      </pre>
      <div className="mt-3 flex justify-end">
        <button type="button" className="btn-primary text-xs" disabled={busy || (stats.added === 0 && stats.removed === 0)} onClick={onRestore}>
          <RotateCcw size={12} aria-hidden /> Restore v{version}
        </button>
      </div>
    </>
  )
}
