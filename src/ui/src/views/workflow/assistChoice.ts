import type { AssistSettings } from '../../api/assist'

/** The provider choices a person sees; each maps to a kind and command. */
export type Choice = 'off' | 'claude' | 'codex' | 'openai' | 'anthropic'

export const choices: { value: Choice; label: string; hint: string }[] = [
  { value: 'off', label: 'Off', hint: 'No data leaves this computer.' },
  { value: 'claude', label: 'Claude subscription (claude command)', hint: 'Runs your own logged-in Claude Code. Subscriptions do not include API access, and Refinery never sees your login.' },
  { value: 'codex', label: 'ChatGPT subscription (codex command)', hint: 'Runs your own logged-in Codex CLI. Its isolation is weaker: it can read files on this computer.' },
  { value: 'openai', label: 'OpenAI-compatible server or API', hint: 'OpenAI, OpenRouter, or a local server such as Ollama or LM Studio. A local server keeps data on this computer.' },
  { value: 'anthropic', label: 'Anthropic API', hint: 'Needs an API key, which is billed separately from a Claude subscription.' },
]

export function choiceOf(settings: AssistSettings): Choice {
  if (settings.kind === 'cli') return settings.command === 'codex' ? 'codex' : 'claude'
  return settings.kind === '' ? 'off' : settings.kind
}

/** Settings for a choice, keeping what still applies from the previous settings. */
export function settingsFor(choice: Choice, previous: AssistSettings): AssistSettings {
  const localOnly = previous.localOnly && (choice === 'openai')
  switch (choice) {
    case 'off': return { kind: '' }
    case 'claude':
    case 'codex': return { kind: 'cli', command: choice, model: previous.model || undefined }
    default: return { kind: choice, model: previous.model, baseUrl: choice === 'openai' ? previous.baseUrl : undefined, keyEnv: previous.keyEnv, localOnly }
  }
}

/** Whether the base URL points at this computer, so no key is needed and local-only can be set. */
export function isLoopback(baseUrl: string | undefined): boolean {
  if (!baseUrl) return false
  try {
    const host = new URL(baseUrl).hostname
    return host === 'localhost' || host === '[::1]' || /^127(\.\d{1,3}){3}$/.test(host)
  } catch {
    return false
  }
}
