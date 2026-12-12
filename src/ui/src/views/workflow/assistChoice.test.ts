import { describe, expect, it } from 'vitest'
import { choiceOf, isLoopback, settingsFor } from './assistChoice'

describe('assistant provider choice', () => {
  it('maps settings to the choice a person sees, and back', () => {
    expect(choiceOf({ kind: '' })).toBe('off')
    expect(choiceOf({ kind: 'cli', command: 'codex' })).toBe('codex')
    expect(choiceOf({ kind: 'cli', command: 'claude' })).toBe('claude')
    expect(choiceOf({ kind: 'openai' })).toBe('openai')
    expect(settingsFor('claude', { kind: 'openai', model: 'm', keyEnv: 'K' })).toEqual({ kind: 'cli', command: 'claude', model: 'm' })
    expect(settingsFor('off', { kind: 'openai', model: 'm' })).toEqual({ kind: '' })
  })

  it('never carries a command, or an API key setting, into the wrong provider', () => {
    const cli = settingsFor('codex', { kind: 'openai', keyEnv: 'SECRET_VAR', baseUrl: 'http://x/v1' })
    expect(cli).not.toHaveProperty('keyEnv')
    expect(cli).not.toHaveProperty('baseUrl')
    const api = settingsFor('anthropic', { kind: 'cli', command: 'claude', baseUrl: 'http://x/v1' })
    expect(api).not.toHaveProperty('command')
    expect(api.baseUrl).toBeUndefined()
  })

  it('keeps local-only only for an OpenAI-compatible server', () => {
    expect(settingsFor('openai', { kind: 'openai', localOnly: true }).localOnly).toBe(true)
    expect(settingsFor('anthropic', { kind: 'openai', localOnly: true }).localOnly).toBeFalsy()
  })

  it('recognises only this computer as local', () => {
    expect(isLoopback('http://localhost:11434/v1')).toBe(true)
    expect(isLoopback('http://127.0.0.1:1234/v1')).toBe(true)
    expect(isLoopback('http://localhost.evil.example/v1')).toBe(false)
    expect(isLoopback('https://api.openai.com/v1')).toBe(false)
    expect(isLoopback('')).toBe(false)
    expect(isLoopback('not a url')).toBe(false)
  })
})
