import { useCallback, useEffect, useState } from 'react'
import clsx from 'clsx'
import { AlertCircle, CheckCircle2, Loader2 } from 'lucide-react'
import type { ComputeNode, TypeScriptScriptSpec, ValidationResult } from '../types'
import { graphApi } from '../api/graph'

// ── ScriptNodeEditor ─────────────────────────────────────────────────────────

interface Props {
  node: ComputeNode
  onSave?: (node: ComputeNode) => void
}

const MODES = ['row', 'table', 'run'] as const

const DEFAULT_SPEC: TypeScriptScriptSpec = {
  code: '// Write your TypeScript here.\n// Export a default function.\nexport default (input: unknown) => {\n  return input\n}\n',
  mode: 'table',
  output_name: 'result',
}

/**
 * Inline editor for script_typescript nodes.
 * Shows a textarea for code, mode selector, and a validate button.
 */
export function ScriptNodeEditor({ node, onSave }: Props) {
  const [spec, setSpec] = useState<TypeScriptScriptSpec>(() => {
    if (node.specJson) {
      try {
        return node.specJson as TypeScriptScriptSpec
      } catch {
        // fall through
      }
    }
    return DEFAULT_SPEC
  })
  const [validation, setValidation] = useState<ValidationResult | null>(null)
  const [saving, setSaving] = useState(false)
  const [validating, setValidating] = useState(false)

  // Reset when node changes.
  useEffect(() => {
    if (node.specJson) {
      try {
        setSpec(node.specJson as TypeScriptScriptSpec)
      } catch {
        setSpec(DEFAULT_SPEC)
      }
    } else {
      setSpec(DEFAULT_SPEC)
    }
    setValidation(null)
  }, [node.id])

  const handleValidate = useCallback(async () => {
    // Optimistically save spec first, then validate.
    setValidating(true)
    setValidation(null)
    try {
      await graphApi.patchNode(node.id, { specJson: spec })
      const result = await graphApi.validateNode(node.id)
      setValidation(result)
    } catch (e) {
      setValidation({ valid: false, errors: [String(e)] })
    } finally {
      setValidating(false)
    }
  }, [node.id, spec])

  const handleSave = useCallback(async () => {
    setSaving(true)
    try {
      const updated = await graphApi.patchNode(node.id, { specJson: spec })
      onSave?.(updated)
    } finally {
      setSaving(false)
    }
  }, [node.id, spec, onSave])

  return (
    <div className="flex flex-col gap-3 h-full">
      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <p className="text-sm font-semibold text-white">{node.name}</p>
          <p className="text-2xs text-gray-500 font-mono">{node.type}</p>
        </div>
        <div className="flex gap-2">
          <button
            type="button"
            onClick={handleValidate}
            disabled={validating}
            className="flex items-center gap-1.5 text-xs px-2.5 py-1 rounded bg-white/10 text-gray-300 hover:bg-white/20 disabled:opacity-50"
          >
            {validating ? (
              <Loader2 className="w-3.5 h-3.5 animate-spin" />
            ) : (
              <CheckCircle2 className="w-3.5 h-3.5" />
            )}
            Validate
          </button>
          <button
            type="button"
            onClick={handleSave}
            disabled={saving}
            className="flex items-center gap-1.5 text-xs px-2.5 py-1 rounded bg-brand text-white hover:bg-brand/90 disabled:opacity-50"
          >
            {saving ? <Loader2 className="w-3.5 h-3.5 animate-spin" /> : null}
            Save
          </button>
        </div>
      </div>

      {/* Mode selector */}
      <div className="flex gap-1">
        {MODES.map((m) => (
          <button
            key={m}
            type="button"
            onClick={() => setSpec((s) => ({ ...s, mode: m }))}
            className={clsx(
              'text-xs px-2.5 py-1 rounded transition-colors',
              spec.mode === m
                ? 'bg-brand text-white'
                : 'bg-white/10 text-gray-400 hover:bg-white/20',
            )}
          >
            {m}
          </button>
        ))}
      </div>

      {/* Code area */}
      <textarea
        value={spec.code}
        onChange={(e) => setSpec((s) => ({ ...s, code: e.target.value }))}
        onKeyDown={(e) => {
          if (e.key === 'Tab') {
            e.preventDefault()
            const el = e.currentTarget
            const start = el.selectionStart
            const end = el.selectionEnd
            const indent = '  '
            const next = el.value.slice(0, start) + indent + el.value.slice(end)
            setSpec((s) => ({ ...s, code: next }))
            // Restore cursor after React re-renders
            requestAnimationFrame(() => {
              el.selectionStart = start + indent.length
              el.selectionEnd = start + indent.length
            })
          }
        }}
        className="flex-1 min-h-[200px] bg-black/40 border border-white/10 rounded p-3 text-sm text-gray-200 font-mono resize-none focus:outline-none focus:border-brand/60"
        spellCheck={false}
        placeholder="// TypeScript code here"
      />

      {/* Output name */}
      <div className="flex items-center gap-2">
        <label className="text-2xs text-gray-500 whitespace-nowrap">Output name:</label>
        <input
          type="text"
          value={spec.output_name}
          onChange={(e) => setSpec((s) => ({ ...s, output_name: e.target.value }))}
          className="flex-1 bg-black/40 border border-white/10 rounded px-2 py-1 text-sm text-gray-200 font-mono focus:outline-none focus:border-brand/60"
          placeholder="result"
        />
      </div>

      {/* Validation result */}
      {validation && (
        <div
          className={clsx(
            'flex items-start gap-2 text-xs p-2 rounded',
            validation.valid ? 'bg-success/15 text-success' : 'bg-danger/15 text-danger',
          )}
        >
          {validation.valid ? (
            <CheckCircle2 className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          ) : (
            <AlertCircle className="w-3.5 h-3.5 mt-0.5 shrink-0" />
          )}
          <div>
            {validation.valid ? (
              <p>Spec is valid.</p>
            ) : (
              <ul className="list-disc list-inside space-y-0.5">
                {(validation.errors ?? []).map((e, i) => (
                  <li key={i}>{e}</li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
