import { workflowApi } from '../api/workflow'
import { SELECTED_PRIMARY_INPUT, type Dataset } from '../types'

export type FieldPair = { expected: string; actual: string }

export function createComparison(projectId: string, legacy: Dataset, replacement: Dataset, keys: FieldPair[], fields: FieldPair[]) {
  const contract = (id: string, name: string, dataset: Dataset, columns: string[]) => ({
    id, name, required: true, fingerprint: { names: [], tokens: [], patterns: {} },
    schema: dataset.columns.filter((column) => columns.includes(column.name)).map(({ name, type }) => ({ name, type, required: true })),
  })
  const pairs = [...keys, ...fields]
  return workflowApi.create({
    name: `Verify ${legacy.name} against ${replacement.name}`, projectId,
    selectedInputs: { [SELECTED_PRIMARY_INPUT]: legacy.id, replacement: replacement.id },
    inputContracts: [contract('main', 'Legacy', legacy, pairs.map((pair) => pair.expected)),
      contract('replacement', 'Replacement', replacement, pairs.map((pair) => pair.actual))],
    steps: [{ id: 'verify-exports', type: 'transform', name: 'Verify exports', enabled: true, position: 0,
      config: { op: 'compare', params: { input: 'replacement', keys, fields } } }],
  })
}
