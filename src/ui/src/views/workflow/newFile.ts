import type { Dataset, Run } from '../../types'
import { publishTime, fileName } from './publishText'

/** The file a dataset came from, else its name. */
export function inputFileName(dataset: Dataset): string {
  return dataset.source?.filePath ? fileName(dataset.source.filePath) : dataset.name
}

/** Names a run's primary input and when it ran. */
export function runInputLabel(run: Run, findDataset: (id: string) => Dataset | undefined): string | null {
  const id = run.binding && run.inputFiles[run.binding.contractId]
  const dataset = id ? findDataset(id) : undefined
  return dataset ? `${inputFileName(dataset)} · run ${publishTime(run.startedAt)}` : null
}
