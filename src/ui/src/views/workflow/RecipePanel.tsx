import { useEffect, useState } from 'react'
import { Check, Copy, ExternalLink, Terminal } from 'lucide-react'
import { workflowApi } from '../../api/workflow'
import { errorMessage } from '../../lib/errors'
import { useToast } from '../../components/ToastProvider'
import { EXIT_CODES, headlessCommand } from './headlessCommand'
import type { Dataset, Workflow } from '../../types'

interface Props {
  workflow: Workflow
  primary: Dataset | undefined
  references: ReadonlyArray<readonly [string, Dataset | undefined]>
  onCopied?: () => void
}

function slug(name: string) {
  return name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'workflow'
}

/**
 * The workflow's recipe file and the exact command that runs it unattended
 * (cron, CI) with the same engine and column matching. The file is the
 * workflow: edits in the app are written to it, and edits to it show here.
 */
export function RecipePanel({ workflow, primary, references, onCopied }: Props) {
  const toast = useToast()
  const recipePath = workflow.recipePath
  const [outPath, setOutPath] = useState('result-{input}.csv')
  const [failOnDrift, setFailOnDrift] = useState(true)
  const [withReport, setWithReport] = useState(true)
  const [copied, setCopied] = useState(false)
  const [recipeText, setRecipeText] = useState<string | null>(null)
  // Refetch whenever the recipe changes (its fingerprint, or the save time for older backends).
  const recipeVersion = workflow.recipeSha256 ?? workflow.updatedAt
  useEffect(() => {
    let cancelled = false
    workflowApi.recipe(workflow.id)
      .then((text) => { if (!cancelled) setRecipeText(text) })
      .catch(() => { if (!cancelled) setRecipeText(null) })
    return () => { cancelled = true }
  }, [workflow.id, recipeVersion])

  async function openInEditor() {
    if (!recipePath) return
    try {
      await workflowApi.openRecipeFile(recipePath)
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  const sourcePath = (d: Dataset | undefined, fallback: string) => d?.source?.filePath || fallback
  const command = headlessCommand({
    recipePath: recipePath || `${slug(workflow.name)}.recipe.yaml`,
    primaryPath: sourcePath(primary, '<input-file>'),
    references: references.map(([name, d]) => [name, sourcePath(d, `<file-for-${name}>`)] as const),
    outPath,
    failOnDrift,
    reportPath: withReport ? 'run-{input}.html' : undefined,
  })

  async function copy() {
    try {
      await navigator.clipboard.writeText(command)
      setCopied(true)
      onCopied?.()
      setTimeout(() => setCopied(false), 1500)
    } catch {
      toast.error('Could not copy to the clipboard')
    }
  }

  return (
    <div className="space-y-4 p-3 text-xs">
      <section className="space-y-2" aria-labelledby="recipe-file">
        <h3 id="recipe-file" className="section-label">Recipe file</h3>
        {recipePath ? (
          <>
            <p className="font-mono text-gray-300 [overflow-wrap:anywhere]" title={recipePath}>
              {/* The file name is what people look for; the folder is context. */}
              <span className="text-gray-500">{recipePath.slice(0, recipePath.search(/[^\\/]*$/))}</span>{recipePath.slice(recipePath.search(/[^\\/]*$/))}
            </p>
            <p className="text-gray-400">
              This file is the workflow. Changes in the app are saved to it, and changes made to it (in an editor, or
              from git) are what runs. Track it in version control to keep its history.
            </p>
            <button type="button" className="btn-ghost px-2 py-0.5 text-xs" onClick={() => void openInEditor()}>
              <ExternalLink size={12} aria-hidden /> Open in editor
            </button>
          </>
        ) : (
          <p className="text-gray-400">This workflow is not in a project folder, so it has no recipe file.</p>
        )}
      </section>

      {recipeText && (
        <section className="space-y-2" aria-labelledby="recipe-text">
          <h3 id="recipe-text" className="section-label">Recipe</h3>
          <pre aria-label="Recipe YAML (read-only)" className="max-h-80 overflow-auto rounded-md border border-surface-border bg-surface p-2 font-mono text-xs leading-relaxed text-gray-200">{recipeText}</pre>
        </section>
      )}

      <section className="space-y-2" aria-labelledby="run-headless">
        <h3 id="run-headless" className="flex items-center gap-1.5 section-label">
          <Terminal size={12} aria-hidden /> Run headless
        </h3>
        <p className="text-gray-400">Run from a terminal, scheduler, or CI using the same engine and column matching as the app. Substitute the input file paths for your run.</p>
        <label className="block space-y-1">
          <span className="text-gray-300">Output file</span>
          <input className="field-input-mono" value={outPath} onChange={(e) => setOutPath(e.target.value)} />
          <span className="block text-gray-400">Placeholders: {'{yyyy-mm}'}, {'{yyyy-mm-dd}'}, {'{yyyy}'}, {'{mm}'}, {'{dd}'}, {'{input}'}</span>
        </label>
        <label className="flex items-start gap-2 text-gray-300">
          <input type="checkbox" className="mt-0.5" checked={withReport} onChange={(e) => setWithReport(e.target.checked)} />
          <span>Write an HTML run report (<code className="font-mono">--report</code>), also for failed runs</span>
        </label>
        <label className="flex items-start gap-2 text-gray-300">
          <input type="checkbox" className="mt-0.5" checked={failOnDrift} onChange={(e) => setFailOnDrift(e.target.checked)} />
          <span>Don't write output when an input drifts (<code className="font-mono">--fail-on-drift</code>)</span>
        </label>
        <div>
          <div className="mb-1 flex items-center">
            <span className="text-gray-300">Command</span>
            <button type="button" className="btn-ghost ml-auto px-2 py-0.5 text-xs" onClick={copy}>
              {copied ? <Check size={12} className="text-success" aria-hidden /> : <Copy size={12} aria-hidden />}
              {copied ? 'Copied' : 'Copy'}
            </button>
          </div>
          <pre className="whitespace-pre-wrap rounded-md border border-surface-border bg-surface p-2 font-mono text-xs leading-relaxed text-gray-200 [overflow-wrap:anywhere]">{command}</pre>
        </div>
        <table className="w-full">
          <caption className="sr-only">Exit codes</caption>
          <tbody>
            {EXIT_CODES.map(([code, meaning]) => (
              <tr key={code} className="align-top">
                <td className="w-8 py-0.5 font-mono text-gray-200">{code}</td>
                <td className="py-0.5 text-gray-400">{meaning}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>

    </div>
  )
}
