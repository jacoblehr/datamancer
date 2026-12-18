import { describe, expect, it } from 'vitest'
import { ApiError, toApiError } from '../index'
import { errorDetails, errorMessage, plainError } from '../../lib/errors'

describe('toApiError', () => {
  it('keeps the status and message of a backend rejection', () => {
    const err = toApiError({ status: 409, message: 'storage is busy' })
    expect(err).toBeInstanceOf(ApiError)
    expect(err).toBeInstanceOf(Error)
    expect([err.status, err.message, err.retryable]).toEqual([409, 'storage is busy', true])
  })

  it('treats a plain string or Error as a local failure', () => {
    expect(toApiError('the backend is restarting').status).toBe(0)
    expect(toApiError(new Error('boom')).message).toBe('boom')
    expect(toApiError({ status: 500, message: 'internal error' }).retryable).toBe(false)
  })
})

describe('errorMessage', () => {
  it('reads Errors, strings and message objects', () => {
    expect(errorMessage(new ApiError(404, 'dataset not found'))).toBe('Dataset not found')
    expect(errorMessage('plain')).toBe('Plain')
    expect(errorMessage({ message: 'shaped' })).toBe('Shaped')
    expect(errorMessage(42)).toBe('42')
    expect(errorDetails(new ApiError(404, 'dataset not found'))).toBe('dataset not found')
  })
})

describe('plainError', () => {
  it('rewrites known backend messages as sentences', () => {
    expect(plainError('step "New step": transform: op is required'))
      .toBe('Step "New step" has no operation yet. Choose one, or remove the step.')
    expect(plainError('compare findings matched fail_on')).toBe('The comparison found differences that held back the output.')
  })

  it('drops internal package prefixes from other messages', () => {
    expect(plainError('step "Trim": duckdb: column "x" not found')).toBe('Step "Trim": Column "x" not found')
    expect(plainError('snapshot: path is required')).toBe('Path is required')
  })
})
