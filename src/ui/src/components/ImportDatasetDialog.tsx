import { useEffect, useMemo, useRef, useState } from 'react'
import { open as openDialog } from '@tauri-apps/plugin-dialog'
import { CheckCircle2, ChevronDown, Database, FileUp, Loader2, Server, Table2, X, XCircle } from 'lucide-react'
import type { DatasetSource, DatasetSourceType } from '../types'
import { importApi } from '../api/import'
import { createRequestTracker, getAutoSelectedTable, withTimeout } from './requestTracking'

type SQLSourceType = Extract<DatasetSourceType, 'sqlite' | 'mysql' | 'postgres'>
type QueryMode = 'table' | 'query'
type ConnStatus = 'idle' | 'checking' | 'ok' | 'error'

interface SQLDraft {
  sourceType: SQLSourceType
  dsn: string
  filePath: string
}

interface Props {
  open: boolean
  onClose: () => void
  onImport: (source: DatasetSource) => Promise<void>
  initialDraft?: SQLDraft | null
  onDraftChange?: (draft: SQLDraft) => void
}

const SQL_TYPES: { value: SQLSourceType; label: string; hint: string }[] = [
  { value: 'sqlite', label: 'SQLite', hint: 'Local .sqlite or .db file' },
  { value: 'postgres', label: 'Postgres', hint: 'host:5432 connection URL' },
  { value: 'mysql', label: 'MySQL', hint: 'host:3306 connection string' },
]

export function ImportDatasetDialog({ open, onClose, onImport, initialDraft, onDraftChange }: Props) {
  const [sourceType, setSourceType] = useState<SQLSourceType>(initialDraft?.sourceType ?? 'sqlite')
  const [queryMode, setQueryMode] = useState<QueryMode>('table')
  const [filePath, setFilePath] = useState(initialDraft?.filePath ?? '')
  const [dsn, setDsn] = useState(initialDraft?.dsn ?? '')
  const [table, setTable] = useState('')
  const [query, setQuery] = useState('')
  const [name, setName] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // Connection detection state
  const [connStatus, setConnStatus] = useState<ConnStatus>('idle')
  const [connError, setConnError] = useState<string | null>(null)
  const [availableTables, setAvailableTables] = useState<string[] | null>(null)
  const [tableDropdownOpen, setTableDropdownOpen] = useState(false)
  const debounceRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const connectionKeyRef = useRef('')
  const tableLookupTrackerRef = useRef(createRequestTracker())
  const queryModeRef = useRef(queryMode)
  const tableRef = useRef(table)

  const selectedType = SQL_TYPES.find((t) => t.value === sourceType) ?? SQL_TYPES[0]
  const connectionValue = sourceType === 'sqlite' ? filePath.trim() || dsn.trim() : dsn.trim()
  const targetValue = queryMode === 'table' ? table.trim() : query.trim()
  const queryLooksSelect = queryMode !== 'query' || query.trim().toLowerCase().startsWith('select')
  const canSubmit = connectionValue.length > 0 && targetValue.length > 0 && queryLooksSelect && !submitting

  const dsnPlaceholder = useMemo(() => {
    if (sourceType === 'postgres') return 'postgres://user:password@localhost:5432/database'
    if (sourceType === 'mysql') return 'user:password@tcp(localhost:3306)/database'
    return '/path/to/database.sqlite'
  }, [sourceType])

  useEffect(() => {
    queryModeRef.current = queryMode
  }, [queryMode])

  useEffect(() => {
    tableRef.current = table
  }, [table])

  useEffect(() => {
    if (!open) return
    const nextKey = `${sourceType}:${connectionValue}`
    if (connectionKeyRef.current && connectionKeyRef.current !== nextKey) {
      setTable('')
      setTableDropdownOpen(false)
    }
    connectionKeyRef.current = nextKey
  }, [connectionValue, open, sourceType])

  useEffect(() => {
    if (!open) return
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose, open])

  // Auto-detect tables whenever the active connection string changes
  useEffect(() => {
    if (debounceRef.current) {
      clearTimeout(debounceRef.current)
      debounceRef.current = null
    }

    if (!open) {
      tableLookupTrackerRef.current.invalidate()
      return
    }

    if (!connectionValue) {
      tableLookupTrackerRef.current.invalidate()
      setConnStatus('idle')
      setConnError(null)
      setAvailableTables(null)
      return
    }

    // Reset UI immediately so stale tables from a previous connection don't linger
    setConnStatus('checking')
    setConnError(null)
    setAvailableTables(null)

    const requestToken = tableLookupTrackerRef.current.begin()

    debounceRef.current = setTimeout(async () => {
      try {
        const source: Pick<DatasetSource, 'type' | 'filePath' | 'dsn'> = {
          type: sourceType,
          ...(sourceType === 'sqlite'
            ? filePath.trim() ? { filePath: filePath.trim() } : { dsn: dsn.trim() }
            : { dsn: dsn.trim() }),
        }
        const result = await withTimeout(
          importApi.listSQLTables(source),
          5000,
          'Connection timed out after 5s',
        )
        if (!tableLookupTrackerRef.current.isCurrent(requestToken)) return
        setAvailableTables(result.tables)
        setConnStatus('ok')
        setConnError(null)
        const nextTable = getAutoSelectedTable(queryModeRef.current, tableRef.current, result.tables)
        if (nextTable !== tableRef.current) {
          setTable(nextTable)
        }
      } catch (err) {
        if (!tableLookupTrackerRef.current.isCurrent(requestToken)) return
        setConnStatus('error')
        setConnError(err instanceof Error ? err.message : String(err))
        setAvailableTables(null)
      }
    }, 700)

    return () => {
      if (debounceRef.current) {
        clearTimeout(debounceRef.current)
        debounceRef.current = null
      }
      tableLookupTrackerRef.current.invalidate()
    }
  }, [connectionValue, open, sourceType])

  // Reset table auto-selection when source type changes
  useEffect(() => {
    setAvailableTables(null)
    setConnStatus('idle')
    setConnError(null)
    setTable('')
  }, [sourceType])

  // Persist draft to parent so settings survive dialog close/reopen
  useEffect(() => {
    onDraftChange?.({ sourceType, dsn, filePath })
  }, [sourceType, dsn, filePath, onDraftChange])

  if (!open) return null

  async function chooseSQLiteFile() {
    const selected = await openDialog({
      multiple: false,
      filters: [{ name: 'SQLite database', extensions: ['sqlite', 'sqlite3', 'db'] }],
    })
    if (selected && typeof selected === 'string') {
      setFilePath(selected)
      setDsn('')
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault()
    if (!canSubmit) return
    setSubmitting(true)
    setError(null)
    const source: DatasetSource = {
      type: sourceType,
      ...(sourceType === 'sqlite'
        ? filePath.trim()
          ? { filePath: filePath.trim() }
          : { dsn: dsn.trim() }
        : { dsn: dsn.trim() }),
      ...(queryMode === 'table' ? { table: table.trim() } : { query: query.trim() }),
      ...(name.trim() ? { name: name.trim() } : {}),
    }
    try {
      await onImport(source)
      onClose()
      setTable('')
      setQuery('')
      setName('')
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/55 px-4 py-6 backdrop-blur-sm" onMouseDown={onClose}>
      <form className="panel max-h-[calc(100vh-3rem)] w-full max-w-lg overflow-y-auto shadow-2xl shadow-black/40" onMouseDown={(e) => e.stopPropagation()} onSubmit={submit}>
        <div className="flex items-center gap-3 border-b border-surface-border px-4 py-3">
          <span className="flex h-8 w-8 flex-none items-center justify-center rounded-lg border border-info/25 bg-info/10 text-info">
            <Database size={16} aria-hidden />
          </span>
          <div className="min-w-0 flex-1">
            <h2 className="text-sm font-semibold text-gray-100">Connect SQL dataset</h2>
            <p className="text-2xs text-gray-600">Import a table or query result as a Refinery dataset.</p>
          </div>
          <button type="button" className="icon-btn h-7 w-7 flex-none" onClick={onClose} aria-label="Close connector dialog">
            <X size={14} aria-hidden />
          </button>
        </div>

        <div className="space-y-4 px-4 py-4">
          {/* Connector type picker */}
          <div>
            <label className="mb-1.5 block text-2xs font-semibold uppercase text-gray-500">Connector</label>
            <div className="grid grid-cols-3 gap-2">
              {SQL_TYPES.map((type) => (
                <button
                  key={type.value}
                  type="button"
                  className={`flex min-h-16 flex-col items-start gap-1 overflow-hidden rounded-lg border px-3 py-2 text-left transition-colors ${
                    sourceType === type.value
                      ? 'border-info/50 bg-info/10 text-gray-100'
                      : 'border-surface-border bg-surface text-gray-500 hover:border-surface-border/80 hover:text-gray-300'
                  }`}
                  onClick={() => setSourceType(type.value)}
                >
                  <span className="flex items-center gap-1.5 text-xs font-semibold">
                    {type.value === 'sqlite' ? <FileUp size={13} aria-hidden /> : <Server size={13} aria-hidden />}
                    {type.label}
                  </span>
                  <span className="break-words text-2xs text-gray-600">{type.hint}</span>
                </button>
              ))}
            </div>
          </div>

          {/* Connection string */}
          <div>
            <div className="mb-1.5 flex items-center justify-between">
              <label className="text-2xs font-semibold uppercase text-gray-500">
                {sourceType === 'sqlite' ? 'Database file or DSN' : 'Connection string'}
              </label>
              {connStatus === 'checking' && (
                <span className="flex items-center gap-1 text-2xs text-gray-500">
                  <Loader2 size={11} className="animate-spin" aria-hidden /> Connecting…
                </span>
              )}
              {connStatus === 'ok' && (
                <span className="flex items-center gap-1 text-2xs text-success">
                  <CheckCircle2 size={11} aria-hidden /> Connected
                </span>
              )}
              {connStatus === 'error' && (
                <span className="flex items-center gap-1 text-2xs text-danger">
                  <XCircle size={11} aria-hidden /> Failed
                </span>
              )}
            </div>

            {sourceType === 'sqlite' ? (
              <div className="flex min-w-0 gap-2">
                <input
                  className="field-input-mono min-w-0 flex-1"
                  value={filePath || dsn}
                  onChange={(e) => { setFilePath(''); setDsn(e.target.value) }}
                  placeholder={dsnPlaceholder}
                  spellCheck={false}
                />
                <button type="button" className="btn-ghost flex-none border border-surface-border text-xs" onClick={chooseSQLiteFile}>
                  <FileUp size={13} aria-hidden />
                  Browse
                </button>
              </div>
            ) : (
              <input
                className="field-input-mono min-w-0 w-full"
                value={dsn}
                onChange={(e) => setDsn(e.target.value)}
                placeholder={dsnPlaceholder}
                spellCheck={false}
                autoComplete="off"
              />
            )}

            {connStatus === 'error' && connError && (
              <p className="mt-1.5 text-2xs text-danger/80">{connError}</p>
            )}
          </div>

          {/* Import target */}
          <div>
            <label className="mb-1.5 block text-2xs font-semibold uppercase text-gray-500">Import</label>
            <div className="mb-2 inline-flex rounded-lg border border-surface-border bg-surface-overlay/70 p-0.5">
              <button
                type="button"
                className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 text-xs transition-colors ${
                  queryMode === 'table' ? 'bg-surface-raised text-gray-100' : 'text-gray-500 hover:text-gray-300'
                }`}
                onClick={() => setQueryMode('table')}
              >
                <Table2 size={12} aria-hidden />
                Table
              </button>
              <button
                type="button"
                className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 text-xs transition-colors ${
                  queryMode === 'query' ? 'bg-surface-raised text-gray-100' : 'text-gray-500 hover:text-gray-300'
                }`}
                onClick={() => setQueryMode('query')}
              >
                SQL
              </button>
            </div>

            {queryMode === 'table' ? (
              availableTables && availableTables.length > 0 ? (
                /* Detected tables dropdown */
                <div className="relative">
                  <button
                    type="button"
                    className="field-input-mono flex w-full items-center justify-between gap-2 text-left"
                    onClick={() => setTableDropdownOpen((o) => !o)}
                    aria-haspopup="listbox"
                    aria-expanded={tableDropdownOpen}
                  >
                    <span className="min-w-0 truncate">{table || <span className="text-gray-600">Select a table…</span>}</span>
                    <ChevronDown size={13} className={`flex-none text-gray-500 transition-transform ${tableDropdownOpen ? 'rotate-180' : ''}`} aria-hidden />
                  </button>
                  {tableDropdownOpen && (
                    <ul
                      role="listbox"
                      className="menu absolute left-0 right-0 top-full z-20 mt-1 max-h-48 overflow-y-auto"
                    >
                      {availableTables.map((t) => (
                        <li key={t}>
                          <button
                            type="button"
                            role="option"
                            aria-selected={t === table}
                            className={`menu-item font-mono ${t === table ? 'text-gray-100' : ''}`}
                            onClick={() => { setTable(t); setTableDropdownOpen(false) }}
                          >
                            <Table2 size={12} className="flex-none text-gray-500" aria-hidden />
                            {t}
                          </button>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
              ) : (
                /* Manual table name input (used before connection detected) */
                <input
                  className="field-input-mono"
                  value={table}
                  onChange={(e) => setTable(e.target.value)}
                  placeholder={connStatus === 'checking' ? 'Detecting tables…' : sourceType === 'postgres' ? 'public.orders' : 'orders'}
                  disabled={connStatus === 'checking'}
                />
              )
            ) : (
              <textarea
                className="field-input-mono min-h-28 resize-y"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="SELECT * FROM orders LIMIT 10000"
                spellCheck={false}
              />
            )}
            {queryMode === 'query' && query.trim() && !queryLooksSelect && (
              <p className="mt-1.5 text-2xs text-danger/80">Only SELECT queries can be imported.</p>
            )}
          </div>

          {/* Dataset name */}
          <div>
            <label className="mb-1.5 block text-2xs font-semibold uppercase text-gray-500">Dataset name</label>
            <input
              className="field-input"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={queryMode === 'table' ? table || selectedType.label : `${selectedType.label} query`}
            />
          </div>

          {error && (
            <div className="rounded-lg border border-danger/30 bg-danger/10 px-3 py-2 text-xs text-danger">
              {error}
            </div>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-surface-border bg-surface-raised/45 px-4 py-3">
          <button type="button" className="btn-ghost text-xs" onClick={onClose} disabled={submitting}>
            Cancel
          </button>
          <button type="submit" className="btn-primary text-xs px-3 py-1.5 disabled:opacity-50" disabled={!canSubmit}>
            {submitting ? <Loader2 size={13} className="animate-spin" aria-hidden /> : <Database size={13} aria-hidden />}
            Import dataset
          </button>
        </div>
      </form>
    </div>
  )
}
