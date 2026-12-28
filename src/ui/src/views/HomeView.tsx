import { useEffect, useEffectEvent, useRef, useState, type MouseEvent, type RefObject } from 'react'
import { invoke, isTauri } from '@tauri-apps/api/core'
import { getCurrentWebview } from '@tauri-apps/api/webview'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { ArrowRight, Boxes, Files, FolderOpen, GraduationCap, Loader2, Plus, Search, Trash2 } from 'lucide-react'
import clsx from 'clsx'
import { useProjectStore } from '../store/projectStore'
import { useToast } from '../components/ToastProvider'
import type { Project, ProjectOverview, SamplePack } from '../types'
import { formatRelativeTime } from '../lib/format'
import { SettingsMenu } from '../components/SettingsMenu'
import { RunHealth } from '../components/RunHealth'
import { Dialog } from '../components/Dialog'
import { projectApi } from '../api/project'
import { errorDetails, errorMessage, ProjectKeptError } from '../lib/errors'
import { ErrorText } from '../components/ErrorText'
import { migrationSample, primarySample } from '../lib/samples'
import { CompareSetup, type CompareDraft } from './CompareSetup'

const dataExtensions = ['csv', 'tsv', 'xlsx', 'json', 'parquet']
const dataFormats = 'CSV, TSV, XLSX, JSON or Parquet'
const sourceUrl = 'https://github.com/jacoblehr/datamancer'

interface Props {
  /** Set when something here opens a project; read on return to restore focus. */
  focusKeyRef: RefObject<string | null>
  onOpenProject: (projectId: string) => void
  onNewProject: () => Promise<void>
  onPrepareComparison: (legacy: string, replacement: string) => Promise<CompareDraft>
  onImportFileToNewProject: (filePath: string) => Promise<void>
  onOpenSample: (id?: string) => Promise<void>
}

type Launch = 'file' | 'compare' | 'project' | 'sample' | 'about'

export function HomeView({ focusKeyRef, onOpenProject, onNewProject, onPrepareComparison, onImportFileToNewProject, onOpenSample }: Props) {
  const { projects, loadProjects, deleteProject } = useProjectStore()
  const toast = useToast()
  const launchRef = useRef<Launch | null>(null)
  const [launch, setLaunch] = useState<Launch | null>(null)
  const [dragging, setDragging] = useState(false)
  const [importError, setImportError] = useState<{ message: string; raw: string } | null>(null)
  const [openingName, setOpeningName] = useState<string | null>(null)
  const errorRef = useRef<HTMLDivElement>(null)
  const refocusRef = useRef<string | null>(null)
  const [query, setQuery] = useState('')
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const [sampleLoading, setSampleLoading] = useState<string | null>(null)
  const [packs, setPacks] = useState<SamplePack[]>([])
  const [overviews, setOverviews] = useState<Record<string, ProjectOverview>>({})
  const busy = launch === 'file' || launch === 'project' || launch === 'sample'

  useEffect(() => {
    projectApi.listSamples().then(setPacks).catch(() => setPacks([]))
  }, [])

  useEffect(() => {
    loadProjects()
    projectApi.overviews()
      .then((list) => setOverviews(Object.fromEntries(list.map((o) => [o.projectId, o]))))
      .catch(() => { /* the project list still works without overviews */ })
  }, [loadProjects])

  function showError(message: string, raw = message) {
    setImportError({ message, raw })
  }

  // A drop can happen with the page scrolled away from the message.
  useEffect(() => { if (importError) errorRef.current?.scrollIntoView({ block: 'nearest' }) }, [importError])

  // Focus returns to whatever opened the last project. Sample tiles and project
  // rows can arrive after the first render, so this retries as they load.
  useEffect(() => {
    const key = focusKeyRef.current
    // Opening a project updates the list before Home is left: wait for the next Home.
    if (!key || launchRef.current) return
    if (document.activeElement && document.activeElement !== document.body) { focusKeyRef.current = null; return }
    const target = document.querySelector<HTMLElement>(`[data-focus-key="${CSS.escape(key)}"]`)
    if (!target) return
    target.focus()
    focusKeyRef.current = null
  }, [focusKeyRef, packs, projects])

  // The launch buttons are disabled while one runs, which drops focus.
  useEffect(() => {
    if (launch || !refocusRef.current) return
    document.querySelector<HTMLElement>(`[data-focus-key="${refocusRef.current}"]`)?.focus()
    refocusRef.current = null
  }, [launch])

  // Native drop callbacks and React clicks can arrive before the next render.
  function beginLaunch(next: Launch) {
    if (launchRef.current) return false
    launchRef.current = next
    setLaunch(next)
    setDragging(false)
    return true
  }

  function endLaunch() {
    launchRef.current = null
    setLaunch(null)
  }

  async function openFile(filePath?: string) {
    if (!beginLaunch('file')) return
    setImportError(null)
    // A drop leaves focus where it was; the card gets it back after its own picker.
    if (!filePath) refocusRef.current = 'open-file'
    let name: string | undefined
    try {
      const selected = filePath ?? await openDialog({
        multiple: false,
        filters: [{ name: 'Data files', extensions: dataExtensions }],
      })
      if (typeof selected !== 'string') return
      name = selected.split(/[\\/]/).pop() || selected
      if (!dataExtensions.some((extension) => selected.toLowerCase().endsWith(`.${extension}`))) {
        showError(`Choose a ${dataFormats} file.`)
        return
      }
      setOpeningName(name)
      focusKeyRef.current = 'open-file'
      await onImportFileToNewProject(selected)
    } catch (err) {
      focusKeyRef.current = null
      const outcome = err instanceof ProjectKeptError
        ? `The project “${err.projectName}” was kept under Recent projects.`
        : 'Nothing was saved.'
      showError(name ? `Couldn’t open ${name}. ${outcome} ${errorMessage(err)}` : errorMessage(err), errorDetails(err))
    } finally {
      setOpeningName(null)
      endLaunch()
    }
  }

  const handleNativeDrag = useEffectEvent((hovering: boolean, paths: string[] = []) => {
    setDragging(hovering && !launchRef.current)
    if (launchRef.current || paths.length === 0) return
    if (paths.length > 1) showError('Drop one file at a time.')
    else void openFile(paths[0])
  })
  useEffect(() => {
    if (!isTauri()) return
    let active = true
    let unlisten: (() => void) | undefined
    // The native webview event supplies real file paths, regardless of which Home element is under the pointer.
    getCurrentWebview().onDragDropEvent(({ payload }) => {
      if (!active) return
      handleNativeDrag(payload.type === 'enter' || payload.type === 'over', payload.type === 'drop' ? payload.paths : undefined)
    }).then((stop) => {
      if (active) unlisten = stop
      else stop()
    }).catch((err) => {
      if (active) showError(errorMessage(err), errorDetails(err))
    })
    return () => { active = false; unlisten?.() }
  }, [])

  async function openSample(id: string) {
    if (!beginLaunch('sample')) return
    setSampleLoading(id)
    focusKeyRef.current = `sample:${id}`
    try {
      await onOpenSample(id)
    } catch (err) {
      focusKeyRef.current = null
      toast.error(errorMessage(err))
    } finally {
      setSampleLoading(null)
      endLaunch()
    }
  }

  async function newProject() {
    if (!beginLaunch('project')) return
    focusKeyRef.current = 'new-project'
    try {
      await onNewProject()
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      endLaunch()
    }
  }

  async function confirmDeleteProject(projectId: string, projectName: string) {
    try {
      await deleteProject(projectId)
      toast.success(`Deleted "${projectName}"`)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeletingId(null)
    }
  }

  function openSource(event: MouseEvent<HTMLAnchorElement>) {
    if (!isTauri()) return
    event.preventDefault()
    void invoke('plugin:shell|open', { path: sourceUrl }).catch((err) => toast.error(errorMessage(err)))
  }

  const filtered = [...projects]
    .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
    .filter((p) => p.name.toLowerCase().includes(query.trim().toLowerCase()))
  // The primary sample leads; the migration sample is the link above the tiles.
  const samples = packs.length
    ? packs.filter((pack) => pack.id !== migrationSample).sort((a, b) => Number(b.id === primarySample) - Number(a.id === primarySample))
    : [{ id: primarySample, projectName: 'Sample: customer export', summary: 'Explore a customer export' }]
  const actions = [
    { key: 'open-file', label: 'Open file', description: 'Explore and profile one export', icon: FolderOpen, run: () => void openFile() },
    { key: 'compare', label: 'Compare two exports', description: 'Check a migration or reconcile two files', icon: Files, run: () => { focusKeyRef.current = 'compare'; beginLaunch('compare') } },
    { key: 'new-project', label: 'New project', description: 'Start from a project folder', icon: Plus, run: () => void newProject() },
  ]

  return (
    <main className="min-h-0 flex-1 overflow-y-auto bg-surface px-6 py-8">
      <div className="mx-auto w-full max-w-5xl space-y-7">
        <header className="flex items-center justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight text-gray-100">Home</h1>
            <p className="mt-1 text-sm text-gray-300">Understand, clean and check a data export on this computer.</p>
          </div>
          <div className="flex items-center gap-2">
            <button type="button" className="btn-ghost text-xs" disabled={busy} onClick={() => beginLaunch('about')}>About</button>
            <SettingsMenu className="icon-btn h-8 w-8 border border-surface-border bg-surface-raised/60" />
          </div>
        </header>

        <section aria-label="Start a project">
          <div className="grid grid-cols-3 gap-3">
            {actions.map(({ key, label, description, icon: Icon, run }) => (
              <button key={key} data-focus-key={key} type="button" aria-label={label} disabled={busy} onClick={run}
                className="panel-soft flex flex-col items-start gap-2 px-4 py-4 text-left hover:border-brand/50 hover:bg-surface-raised focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand disabled:opacity-60">
                <Icon size={19} className="text-brand" aria-hidden />
                <span className="text-sm font-semibold text-gray-100">{label}</span>
                <span className="text-xs text-gray-400">{description}</span>
              </button>
            ))}
          </div>
          <p role="status" className="mt-2.5 text-xs text-gray-400">
            {launch === 'file' ? (openingName ? `Opening ${openingName}…` : 'Opening file…') : `Drop a ${dataFormats} file anywhere on Home.`}
          </p>
          <button type="button" data-focus-key={`sample:${migrationSample}`} disabled={busy} onClick={() => void openSample(migrationSample)}
            className="mt-1 inline-flex items-center gap-1.5 rounded text-xs text-brand underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand disabled:opacity-60">
            Try the invoice migration sample
            {sampleLoading === migrationSample && <Loader2 size={11} className="animate-spin" aria-hidden />}
          </button>
          {importError && (
            <div ref={errorRef} role="alert" className="mt-2 rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-xs text-danger">
              <ErrorText raw={importError.raw} message={importError.message} />
            </div>
          )}
        </section>

        <section aria-labelledby="sample-heading">
          <h2 id="sample-heading" className="section-label mb-2 flex items-center gap-1.5"><GraduationCap size={14} className="text-brand" aria-hidden /> Samples</h2>
          <ul className="grid grid-cols-4 gap-2">
            {samples.map((pack) => (
              <li key={pack.id} className="min-w-0">
                <button type="button" data-focus-key={`sample:${pack.id}`} onClick={() => void openSample(pack.id)} disabled={busy}
                  aria-describedby={pack.id === primarySample ? 'primary-sample-badge primary-sample-name' : undefined}
                  title={pack.summary}
                  className={clsx('panel-soft relative flex h-full w-full items-center justify-center px-2 py-2 text-center text-xs font-medium text-gray-200 hover:border-brand/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand disabled:opacity-60',
                    pack.id === primarySample && '!border-brand !bg-brand/5')}>
                  {sampleLoading === pack.id && <Loader2 size={11} className="absolute right-1 top-1 animate-spin text-brand" aria-hidden />}
                  {pack.id === primarySample ? (
                    <span className="whitespace-nowrap">
                      Open sample
                      <span id="primary-sample-badge" className="ml-2 text-2xs font-semibold leading-none tracking-wide text-brand" aria-hidden>Start here</span>
                      <span id="primary-sample-name" hidden>{pack.summary}</span>
                    </span>
                  ) : <span className="min-w-0 break-words">{sampleTitle(pack.projectName)}</span>}
                </button>
              </li>
            ))}
          </ul>
        </section>

        <section aria-labelledby="projects-heading">
          <div className="mb-2 flex min-h-8 items-center justify-between gap-3">
            <h2 id="projects-heading" className="section-label">Recent projects</h2>
            {projects.length > 3 && (
              <label className="relative block">
                <Search size={14} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
                <input className="field-input w-48 pl-8" value={query} onChange={(e) => setQuery(e.target.value)}
                  placeholder="Search projects" aria-label="Search projects" />
              </label>
            )}
          </div>
          {projects.length === 0 ? (
            <p className="panel-soft px-4 py-3 text-sm text-gray-400">No projects yet</p>
          ) : filtered.length === 0 ? (
            <div className="panel-soft flex items-center justify-between gap-2 px-4 py-2 text-sm text-gray-400">
              No matching projects <button type="button" className="btn-ghost text-xs" onClick={() => setQuery('')}>Clear search</button>
            </div>
          ) : (
            <ul className="panel-soft divide-y divide-surface-border">
              {filtered.map((project) => (
                <ProjectRow key={project.id} project={project} overview={overviews[project.id]}
                  disabled={busy} onOpen={() => { if (beginLaunch('project')) { focusKeyRef.current = `project:${project.id}`; onOpenProject(project.id) } }}
                  onDelete={() => setDeletingId(project.id)}
                  confirming={deletingId === project.id} onConfirm={() => void confirmDeleteProject(project.id, project.name)}
                  onCancel={() => setDeletingId(null)} />
              ))}
            </ul>
          )}
        </section>
      </div>
      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center border-2 border-brand bg-surface/80" aria-hidden>
          <span className="rounded-lg border border-brand bg-surface-raised px-5 py-3 text-sm font-semibold text-gray-100">Drop to open file</span>
        </div>
      )}
      {launch === 'compare' && <CompareSetup onClose={endLaunch} onPrepare={onPrepareComparison} />}
      <Dialog open={launch === 'about'} onClose={endLaunch} title="About Datamancer">
        <p className="mt-3 text-sm text-gray-300">Data migration verification. Transform, compare and verify your data. Save each workflow as a recipe and rerun it on the next export, here or from the command line.</p>
        <p className="mt-3 text-sm text-gray-300"><strong>Local-first.</strong> Your data and workflows stay on your machine.</p>
        <p className="mt-3 text-xs text-gray-400">
          Datamancer is free software under the GNU Affero General Public License, version 3.{' '}
          <a className="text-brand underline" href={sourceUrl} target="_blank" rel="noreferrer" onClick={openSource}>Source code and licence notices</a>
        </p>
        <div className="mt-4 flex justify-end">
          <button type="button" className="btn-ghost text-xs" onClick={endLaunch}>Close</button>
        </div>
      </Dialog>
    </main>
  )
}

function ProjectRow({ project, overview, disabled, onOpen, onDelete, confirming, onConfirm, onCancel }: {
  project: Project
  overview?: ProjectOverview
  disabled: boolean
  onOpen: () => void
  onDelete: () => void
  confirming: boolean
  onConfirm: () => void
  onCancel: () => void
}) {
  const run = overview?.workflows.reduce<ProjectOverview['workflows'][number]['lastRun']>((latest, workflow) => {
    const candidate = workflow.lastRun
    return candidate && (!latest || Date.parse(candidate.startedAt) > Date.parse(latest.startedAt)) ? candidate : latest
  }, undefined)
  const name = project.sample ? sampleTitle(project.name) : project.name
  return (
    <li className="group flex items-center">
      {confirming ? (
        <div className="p-3">
          <p className="mb-1 text-xs font-semibold text-danger">Remove "{project.name}" from Datamancer?</p>
          <p className="mb-2 text-xs text-gray-400">Its run history is deleted. The project folder, with its recipe and data files, stays on disk.</p>
          <div className="flex gap-2">
            <button type="button" className="btn-danger px-2.5 py-1 text-xs" disabled={disabled} onClick={onConfirm}>Remove</button>
            <button type="button" className="btn-ghost border border-surface-border px-2.5 py-1 text-xs" onClick={onCancel}>Cancel</button>
          </div>
        </div>
      ) : (
        <>
          <button type="button" data-focus-key={`project:${project.id}`} onClick={onOpen} disabled={disabled} aria-label={`Open ${name}`}
            className="grid min-w-0 flex-1 grid-cols-[auto_minmax(0,1fr)_7rem_minmax(0,14rem)_auto] items-center gap-3 rounded px-3 py-2.5 text-left hover:bg-surface-overlay/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-brand">
            <Boxes size={16} className="text-gray-500" aria-hidden />
            <span className="truncate text-sm font-medium text-gray-100" title={name}>{name}</span>
            <span className="text-xs text-gray-400">Updated {formatRelativeTime(project.updatedAt)}</span>
            {run ? <RunHealth run={run} compact /> : <span className="text-xs text-gray-400">No runs yet</span>}
            <ArrowRight size={14} className="text-gray-500" aria-hidden />
          </button>
          <button type="button" aria-label={`Delete ${project.name}`} disabled={disabled} onClick={onDelete}
            className="icon-btn mr-2 h-7 w-7 shrink-0 text-gray-500 hover:bg-danger/20 hover:text-danger">
            <Trash2 size={13} aria-hidden />
          </button>
        </>
      )}
    </li>
  )
}

/** "Sample: contact list cleanup" → "Contact list cleanup". */
export function sampleTitle(projectName: string): string {
  const name = projectName.replace(/^Sample:\s*/, '')
  return name.charAt(0).toUpperCase() + name.slice(1)
}
