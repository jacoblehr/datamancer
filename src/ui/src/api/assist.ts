import { api } from './index'
import type { DraftItem, RecipeReport } from './recipes'

/** '' means the assistant is off. 'cli' runs the user's own claude or codex command. */
export type AssistKind = '' | 'openai' | 'anthropic' | 'cli'

/** Everything about a provider except its key, which is never in settings. */
export interface AssistSettings {
  kind: AssistKind
  model?: string
  baseUrl?: string
  /** Name of an environment variable that holds the API key. */
  keyEnv?: string
  /** 'claude' or 'codex' for kind 'cli'. */
  command?: string
  localOnly?: boolean
}

export interface AssistView {
  settings: AssistSettings
  configured: boolean
  local: boolean
  keyStored: boolean
  installed: Record<string, boolean>
}

/** Exactly what a refinement sends. Shown before the first request. */
export interface AssistPrompt {
  provider: string
  local: boolean
  request: { system: string; prompt: string }
  hash: string
  bytes: number
}

export interface AssistResult {
  recipe: string
  validation: RecipeReport
  steps: DraftItem[]
  retried: boolean
  provider: string
}

export interface AssistJob {
  id: string
  state: 'running' | 'done' | 'failed' | 'cancelled'
  result?: AssistResult
  error?: string
}

export const assistApi = {
  settings(): Promise<AssistView> {
    return api('GET', '/assist/settings')
  },
  saveSettings(settings: AssistSettings): Promise<AssistView> {
    return api('PUT', '/assist/settings', settings)
  },
  /** Stores the key in the OS keychain. It is never returned. */
  saveKey(key: string): Promise<AssistView> {
    return api('PUT', '/assist/key', { key })
  },
  removeKey(): Promise<AssistView> {
    return api('DELETE', '/assist/key')
  },
  /** Sends a fixed message that contains no dataset data. */
  test(): Promise<{ ok: boolean; provider: string; local: boolean }> {
    return api('POST', '/assist/test')
  },
  prompt(datasetId: string, goal: string): Promise<AssistPrompt> {
    return api('POST', `/datasets/${datasetId}/assist/prompt`, { goal })
  },
  /** Starts a refinement; `promptHash` must be the hash of the prompt the user was shown. */
  start(datasetId: string, goal: string, promptHash: string): Promise<{ jobId: string }> {
    return api('POST', `/datasets/${datasetId}/assist/generate`, { goal, promptHash })
  },
  job(id: string): Promise<AssistJob> {
    return api('GET', `/assist/jobs/${id}`)
  },
  cancel(id: string): Promise<{ state: string }> {
    return api('DELETE', `/assist/jobs/${id}`)
  },
}
