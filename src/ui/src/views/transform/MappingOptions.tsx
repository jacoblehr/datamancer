import { useState } from 'react'
import { Loader2, Minus, Plus, Sparkles } from 'lucide-react'
import { useDatasetStore } from '../../store/datasetStore'
import { errorMessage } from '../../lib/errors'
import { suggestMapping } from '../workflow/valueClusters'
import type { EnumPair } from './spec'
import { Field } from './Field'

export function MappingOptions({ datasetId, columns, enumPairs, onSuggest, updateEnumPair, addEnumPair, removeEnumPair }: {
  datasetId: string
  columns: string[]
  enumPairs: EnumPair[]
  onSuggest: (pairs: EnumPair[]) => void
  updateEnumPair: (index: number, field: 'from' | 'to', value: string) => void
  addEnumPair: () => void
  removeEnumPair: (index: number) => void
}) {
  const { profiles, profileDataset } = useDatasetStore()
  const [suggesting, setSuggesting] = useState(false)
  const [suggestNote, setSuggestNote] = useState<string | null>(null)

  async function suggestValues() {
    if (columns.length !== 1) return
    setSuggesting(true)
    setSuggestNote(null)
    try {
      const profile = profiles[datasetId] ?? await profileDataset(datasetId)
      const column = profile.columnProfiles.find((c) => c.name === columns[0])
      const values = (column?.distribution?.length ? column.distribution.map((b) => ({ value: b.label, count: b.count }))
        : (column?.topValues ?? []).map((t) => ({ value: t.value, count: t.count })))
      const mapping = suggestMapping(values)
      const pairs = Object.entries(mapping).map(([from, to]) => ({ from, to }))
      if (pairs.length === 0) {
        setSuggestNote('No variant spellings found among the most common values.')
        return
      }
      onSuggest(pairs)
      setSuggestNote(`Suggested ${pairs.length} mapping${pairs.length === 1 ? '' : 's'} from the ${values.length} most common values. Review before saving.`)
    } catch (err) {
      setSuggestNote(errorMessage(err))
    } finally {
      setSuggesting(false)
    }
  }

  return (
    <Field label="Value mapping">
      <div className="space-y-1.5">
        <button
          type="button"
          className="btn-ghost w-full border border-surface-border py-1 text-xs disabled:opacity-50"
          disabled={columns.length !== 1 || suggesting}
          onClick={() => void suggestValues()}
          title={columns.length !== 1 ? 'Select one column first' : 'Group spellings like N, north and NORTH into one value'}
        >
          {suggesting ? <Loader2 size={12} className="animate-spin" aria-hidden /> : <Sparkles size={12} className="text-brand" aria-hidden />}
          Suggest from the data
        </button>
        {suggestNote && <p className="text-xs text-gray-400" role="status">{suggestNote}</p>}
        <div className="grid grid-cols-[1fr_1fr_auto] gap-1 text-2xs text-gray-500 px-1">
          <span>From</span><span>To</span><span />
        </div>
        {enumPairs.map((pair, i) => (
          <div key={i} className="grid grid-cols-[1fr_1fr_auto] gap-1 items-center">
            <input
              className="field-input py-1 text-xs"
              placeholder="old value"
              aria-label={`From value ${i + 1}`}
              value={pair.from}
              onChange={(e) => updateEnumPair(i, 'from', e.target.value)}
            />
            <input
              className="field-input py-1 text-xs"
              placeholder="new value"
              aria-label={`To value ${i + 1}`}
              value={pair.to}
              onChange={(e) => updateEnumPair(i, 'to', e.target.value)}
            />
            <button
              className="icon-btn h-6 w-6 text-gray-500 hover:text-danger"
              onClick={() => removeEnumPair(i)}
              aria-label={`Remove mapping ${i + 1}`}
            >
              <Minus size={12} />
            </button>
          </div>
        ))}
        <button
          className="flex items-center gap-1 text-2xs text-brand/70 hover:text-brand mt-0.5"
          onClick={addEnumPair}
        >
          <Plus size={11} aria-hidden /> Add row
        </button>
      </div>
    </Field>
  )
}
