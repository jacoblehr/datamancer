import { describe, expect, it } from 'vitest'
import { ApiError, toApiError } from '../index'
import { errorMessage } from '../../lib/errors'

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
    expect(errorMessage(new ApiError(404, 'dataset not found'))).toBe('dataset not found')
    expect(errorMessage('plain')).toBe('plain')
    expect(errorMessage({ message: 'shaped' })).toBe('shaped')
    expect(errorMessage(42)).toBe('42')
  })
})
