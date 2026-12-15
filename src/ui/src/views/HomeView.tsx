import { useEffect, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import {
  ArrowRight,
  Boxes,
  GraduationCap,
  Loader2,
  Plus,
  Search,
  Sparkles,
  Trash2,
  UploadCloud,
} from 'lucide-react'
import { useProjectStore } from '../store/projectStore'
import { useToast } from '../components/ToastProvider'
import type { Project, ProjectOverview, SamplePack } from '../types'
import { formatRelativeTime } from '../lib/format'
import { getThemePreference, setThemePreference, type ThemePreference } from '../lib/theme'
import { RunHealth } from '../components/RunHealth'
import { projectApi } from '../api/project'
import { errorMessage } from '../lib/errors'

interface Props {
  onOpenProject: (projectId: string) => void
  onNewProject: () => Promise<void>
  onImportFileToNewProject: (filePath: string) => Promise<void>
  onOpenSample: (id?: string) => Promise<void>
}

/**
 * Home screen — list of projects (workspaces), create or import to start.
 */
export function HomeView({ onOpenProject, onNewProject, onImportFileToNewProject, onOpenSample }: Props) {
  const { projects, loadProjects, deleteProject } = useProjectStore()
  const toast = useToast()
  const [dragging, setDragging] = useState(false)
  const [loading, setLoading] = useState(false)
  const [importError, setImportError] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [deletingId, setDeletingId] = useState<string | null>(null)
  const [sampleLoading, setSampleLoading] = useState<string | null>(null)
  const [packs, setPacks] = useState<SamplePack[]>([])
  const [theme, setTheme] = useState<ThemePreference>(getThemePreference)

  useEffect(() => {
    projectApi.listSamples().then(setPacks).catch(() => setPacks([]))
  }, [])

  async function openSample(id = 'orders') {
    setSampleLoading(id)
    try {
      await onOpenSample(id)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSampleLoading(null)
    }
  }

  async function newProject() {
    try {
      await onNewProject()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }
  const dragDepthRef = useRef(0)

  async function handleDeleteProject(e: React.MouseEvent, projectId: string, _projectName: string) {
    e.stopPropagation()
    setDeletingId(projectId)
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

  const [overviews, setOverviews] = useState<Record<string, ProjectOverview>>({})
  useEffect(() => {
    loadProjects()
    projectApi.overviews()
      .then((list) => setOverviews(Object.fromEntries(list.map((o) => [o.projectId, o]))))
      .catch(() => { /* cards fall back to name and date */ })
  }, [loadProjects])

  const sorted = [...projects].sort(
    (a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime(),
  )
  const filtered = sorted.filter((p) =>
    p.name.toLowerCase().includes(query.trim().toLowerCase()),
  )

  async function handleDrop(e: React.DragEvent) {
    e.preventDefault()
    dragDepthRef.current = 0
    setDragging(false)
    const dt = e.dataTransfer
    // SAFETY: Tauri's webview adds an optional `paths` array to drop events; in a
    // plain browser it is absent and the file picker is used instead.
    const tauriPaths = (dt as unknown as { paths?: string[] }).paths
    const firstPath = tauriPaths?.[0]
    if (firstPath) {
      await handleImport(firstPath)
    } else {
      await openFilePicker()
    }
  }

  async function openFilePicker() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'Data files', extensions: ['csv', 'xlsx', 'json', 'parquet'] }],
    })
    if (selected && typeof selected === 'string') {
      await handleImport(selected)
    }
  }

  async function handleImport(filePath: string) {
    setLoading(true)
    setImportError(null)
    try {
      await onImportFileToNewProject(filePath)
    } catch (err) {
      setImportError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }

  // Someone with projects comes back to them; the drop zone and samples
  // that onboard a first-time user follow, with the samples folded away.
  const returning = projects.length > 0
  const dropZone = (
    <>
    {/* Drop zone: also a button that opens the file picker. */}
    <div
      role="button"
      tabIndex={0}
      aria-label="Choose a file to import, or drop one here"
      onClick={openFilePicker}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          openFilePicker()
        }
      }}
      onDragEnter={(e) => {
        e.preventDefault()
        dragDepthRef.current += 1
        setDragging(true)
      }}
      onDragOver={(e) => { e.preventDefault(); setDragging(true) }}
      onDragLeave={(e) => {
        e.preventDefault()
        dragDepthRef.current = Math.max(0, dragDepthRef.current - 1)
        if (dragDepthRef.current === 0) setDragging(false)
      }}
      onDrop={handleDrop}
      className={`
        relative w-full max-w-3xl border border-dashed rounded-xl p-8 flex flex-col items-center gap-5
        transition-all cursor-pointer select-none panel-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand
        ${dragging
          ? 'border-brand bg-brand/10 scale-[1.01] shadow-lg shadow-brand/10'
          : 'hover:border-brand/50 hover:bg-surface-raised/80'}
      `}
    >
      <div className={`flex h-16 w-16 items-center justify-center rounded-xl border transition-colors ${
        dragging ? 'border-brand/50 bg-brand/15 text-brand' : 'border-surface-border bg-surface-raised text-gray-400'
      }`}>
        <UploadCloud size={32} aria-hidden />
      </div>
      <div className="text-center">
        <p className="text-base text-gray-200 font-semibold">
          {dragging ? 'Drop to create a project' : 'Drop a file here, or click to choose one'}
        </p>
        <p className="text-xs text-gray-400 mt-1.5">Refinery creates a project and a workflow that uses this file as its input. Database tables can be imported from a project.</p>
        <div className="mt-4 flex justify-center gap-2">
          {['CSV', 'TSV', 'XLSX', 'JSON', 'Parquet'].map((format) => (
            <span key={format} className="rounded-full border border-surface-border bg-surface px-2.5 py-1 text-xs font-medium text-gray-400">
              {format}
            </span>
          ))}
        </div>
      </div>
      {loading && (
        <div className="absolute inset-0 bg-surface/70 rounded-xl flex items-center justify-center backdrop-blur-[1px]">
          <span className="inline-flex items-center gap-2 text-sm text-gray-300">
            <span className="h-2 w-2 rounded-full bg-brand animate-pulse" aria-hidden />
            Importing…
          </span>
        </div>
      )}
    </div>
    </>
  )
  const samples = (
    <>
    {/* Sample project */}
    <section className="mt-4 w-full max-w-3xl panel-soft flex flex-wrap items-center gap-4 p-4" aria-labelledby="sample-heading">
      <span className="flex h-10 w-10 flex-none items-center justify-center rounded-lg border border-brand/30 bg-brand/10 text-brand">
        <GraduationCap size={20} aria-hidden />
      </span>
      <div className="min-w-0 flex-1">
        <h2 id="sample-heading" className="text-sm font-semibold text-gray-100">New here? Open the sample project</h2>
        <p className="mt-0.5 text-xs text-gray-400">
          A messy monthly orders export with a 12-step cleanup workflow, a price list to join, and next month's file to
          show renamed columns and drift. A short checklist walks you through it.
        </p>
      </div>
      <button className="btn-primary text-xs" onClick={() => void openSample()} disabled={sampleLoading !== null}>
        {sampleLoading === 'orders' ? <Loader2 size={14} className="animate-spin" aria-hidden /> : <GraduationCap size={14} aria-hidden />}
        {sampleLoading === 'orders' ? 'Setting up…' : 'Open sample'}
      </button>
      {packs.length > 1 && (
        <div className="w-full border-t border-surface-border pt-3">
          <h3 className="mb-2 text-xs font-medium text-gray-300">More samples</h3>
          <ul className="grid gap-2 sm:grid-cols-2">
            {packs.filter((p) => p.id !== 'orders').map((pack) => (
              <li key={pack.id}>
                <button
                  type="button"
                  className="flex h-full w-full items-start gap-2 rounded-lg border border-surface-border bg-surface/50 p-2.5 text-left hover:border-brand/40 disabled:opacity-60"
                  onClick={() => void openSample(pack.id)}
                  disabled={sampleLoading !== null}
                >
                  {sampleLoading === pack.id
                    ? <Loader2 size={14} className="mt-0.5 flex-none animate-spin text-brand" aria-hidden />
                    : <Boxes size={14} className="mt-0.5 flex-none text-brand" aria-hidden />}
                  <span className="min-w-0">
                    <span className="block text-xs font-medium text-gray-100">{sampleTitle(pack.projectName)}</span>
                    <span className="mt-0.5 block text-xs text-gray-400">{pack.summary}</span>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
    </>
  )
  const projectList = (
    <>
    {/* Projects list */}
    <section className={`${returning ? 'mt-2' : 'mt-10'} w-full max-w-3xl`}>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xs font-semibold uppercase tracking-wider text-gray-500">Projects</h2>
          <p className="mt-1 text-xs text-gray-500">
            {projects.length === 0 ? 'Nothing saved yet' : `${projects.length} project${projects.length === 1 ? '' : 's'}`}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <label className="relative block">
            <Search size={14} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-500" aria-hidden />
            <input
              className="field-input w-48 pl-8"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search projects"
            />
          </label>
        </div>
      </div>

      {projects.length === 0 ? (
        <div className="panel-soft py-10 text-center">
          <Boxes size={28} className="mx-auto mb-3 text-gray-500" aria-hidden />
          <p className="text-gray-400 text-sm font-medium">No projects yet</p>
          <p className="text-xs text-gray-500 mt-1.5">Drop a file above or create a blank project to get started.</p>
        </div>
      ) : filtered.length === 0 ? (
        <div className="panel-soft py-10 text-center">
          <Search size={26} className="mx-auto mb-3 text-gray-500" aria-hidden />
          <p className="text-gray-400 text-sm font-medium">No matching projects</p>
          <button className="btn-ghost mt-3 text-xs" onClick={() => setQuery('')}>Clear search</button>
        </div>
      ) : (
        <ul className="grid gap-2 sm:grid-cols-2">
          {filtered.map((p) => (
            <ProjectCard
              key={p.id}
              project={p}
              overview={overviews[p.id]}
              onClick={() => onOpenProject(p.id)}
              onDeleteRequest={(e) => handleDeleteProject(e, p.id, p.name)}
              confirmingDelete={deletingId === p.id}
              onConfirmDelete={() => confirmDeleteProject(p.id, p.name)}
              onCancelDelete={() => setDeletingId(null)}
            />
          ))}
        </ul>
      )}
    </section>
    </>
  )

  return (
    <div className="min-h-screen bg-surface flex flex-col items-center px-6 py-10 overflow-y-auto">
      <header className="mb-8 w-full max-w-3xl">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="inline-flex items-center gap-2 rounded-full border border-brand/25 bg-brand/10 px-2.5 py-1 text-2xs font-semibold uppercase tracking-wider text-brand">
              <Sparkles size={12} aria-hidden />
              Local-first
            </div>
            <h1 className="mt-3 text-4xl font-bold text-gray-100 tracking-tight">Refinery</h1>
            <p className="text-gray-400 mt-2 text-sm max-w-md">Explore, clean, and transform data from files or databases. Save your steps as a workflow to reuse on other datasets.</p>
          </div>
          <div className="flex flex-shrink-0 items-center gap-2">
          <label className="flex items-center gap-1.5 text-xs text-gray-400">
            Theme
            <select
              className="field-input w-auto py-1"
              value={theme}
              onChange={(e) => { const next = e.target.value as ThemePreference; setTheme(next); setThemePreference(next) }}
            >
              <option value="dark">Dark</option>
              <option value="light">Light</option>
              <option value="system">Match system</option>
            </select>
          </label>
          <button className="btn-ghost border border-surface-border bg-surface-raised/60 text-xs flex-shrink-0" onClick={() => void newProject()}>
            <Plus size={14} aria-hidden />
            New project
          </button>
          </div>
        </div>
      </header>

      {returning ? (
        <>
          {projectList}
          <div className="mt-8 flex w-full justify-center">{dropZone}</div>
          {importError && (
        <div className="mt-3 w-full max-w-3xl bg-danger/10 border border-danger/30 rounded-lg px-3 py-2 text-xs text-danger">
              {importError}
        </div>
      )}
          <details className="mt-4 w-full max-w-3xl">
            <summary className="cursor-pointer select-none text-xs font-semibold uppercase tracking-wider text-gray-500 hover:text-gray-300">Samples</summary>
            {samples}
          </details>
        </>
      ) : (
        <>
          {dropZone}
          {samples}
          {importError && (
        <div className="mt-3 w-full max-w-3xl bg-danger/10 border border-danger/30 rounded-lg px-3 py-2 text-xs text-danger">
              {importError}
        </div>
      )}
          {projectList}
        </>
      )}
      <footer className="mt-auto pt-8 text-center text-2xs text-gray-500">
        Refinery is free software under the GNU Affero General Public License, version 3. Source code and licence notices:{' '}
        <span className="select-all">https://github.com/jacoblehr/refinery</span>
      </footer>
    </div>
  )
}


function ProjectCard({
  project,
  overview,
  onClick,
  onDeleteRequest,
  confirmingDelete,
  onConfirmDelete,
  onCancelDelete,
}: {
  project: Project
  overview?: ProjectOverview
  onClick: () => void
  onDeleteRequest: (e: React.MouseEvent) => void
  confirmingDelete: boolean
  onConfirmDelete: () => void
  onCancelDelete: () => void
}) {
  return (
    <li className="group relative">
      {confirmingDelete ? (
        <div className="panel p-4 border-danger/40 bg-danger/5">
          <p className="text-xs font-semibold text-danger mb-2">Remove "{project.name}" from Refinery?</p>
          <p className="text-2xs text-gray-500 mb-3">Its run history is deleted. The project folder, with its recipe and data files, stays on disk.</p>
          <div className="flex gap-2">
            <button className="btn-danger text-xs px-2.5 py-1" onClick={onConfirmDelete}>Remove</button>
            <button className="btn-ghost text-xs px-2.5 py-1 border border-surface-border" onClick={onCancelDelete}>Cancel</button>
          </div>
        </div>
      ) : (
        <>
        <button
          className="group w-full panel p-4 pr-11 text-left hover:border-brand/40 hover:bg-surface-overlay/20 transition-all"
          onClick={onClick}
        >
          <div className="flex items-start gap-3 min-w-0">
            <span className="flex h-9 w-9 flex-none items-center justify-center rounded-lg border border-surface-border bg-surface text-gray-500 group-hover:border-brand/40 group-hover:text-brand transition-colors mt-0.5">
              <Boxes size={16} aria-hidden />
            </span>
            <div className="min-w-0 flex-1">
              <span className="flex items-center gap-2">
                <span className="block truncate text-sm font-semibold text-gray-100 group-hover:text-gray-50 transition-colors">{project.name}</span>
                {project.sample && <span className="badge-info flex-none">Sample</span>}
              </span>
              <p className="mt-1 text-xs text-gray-400">
                {overview
                  ? `${overview.workflows.length} workflow${overview.workflows.length === 1 ? '' : 's'} · ${overview.datasets} dataset${overview.datasets === 1 ? '' : 's'} · updated ${formatRelativeTime(project.updatedAt)}`
                  : `Updated ${formatRelativeTime(project.updatedAt)}`}
              </p>
              {latestRun(overview) && (
                <div className="mt-1.5"><RunHealth run={latestRun(overview)} compact /></div>
              )}
            </div>
            <ArrowRight size={15} className="flex-none text-gray-500 transition-all mt-0.5 group-hover:translate-x-0.5 group-hover:text-brand" aria-hidden />
          </div>
        </button>
        <button
          type="button"
          aria-label={`Delete ${project.name}`}
          className="absolute top-2 right-2 flex h-6 w-6 items-center justify-center rounded text-gray-500 opacity-0 transition-opacity hover:bg-danger/20 hover:text-danger focus:opacity-100 group-hover:opacity-100"
          onClick={onDeleteRequest}
        >
          <Trash2 size={12} aria-hidden />
        </button>
        </>
      )}
    </li>
  )
}

/** The most recent run across a project's workflows. */
function latestRun(overview?: ProjectOverview) {
  return overview?.workflows
    .map((w) => w.lastRun)
    .filter((r) => r !== undefined)
    .sort((a, b) => b.startedAt.localeCompare(a.startedAt))[0]
}

/** "Sample: contact list cleanup" → "Contact list cleanup". */
export function sampleTitle(projectName: string): string {
  const name = projectName.replace(/^Sample:\s*/, '')
  return name.charAt(0).toUpperCase() + name.slice(1)
}
