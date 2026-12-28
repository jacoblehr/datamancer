import { invoke } from '@tauri-apps/api/core'

/**
 * A failed backend call. `status` is the HTTP status, or 0 when no response
 * arrived (the backend is restarting or the request was invalid).
 */
export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }

  /** The backend could not take the request now (busy or restarting); retrying later may work. */
  get retryable(): boolean {
    return this.status === 0 || this.status === 409 || this.status === 503
  }
}

/** Converts the Tauri command's rejection (`{status, message}` or a string) into an ApiError. */
export function toApiError(reason: unknown): ApiError {
  if (reason instanceof ApiError) return reason
  if (reason && typeof reason === 'object' && 'message' in reason) {
    const { status, message } = reason as { status?: unknown; message?: unknown }
    return new ApiError(typeof status === 'number' ? status : 0, String(message))
  }
  return new ApiError(0, reason instanceof Error ? reason.message : String(reason))
}

/**
 * Calls the Go backend via the Tauri `invoke_backend` command.
 * All backend HTTP requests flow through this function.
 */
export async function api<T>(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH',
  path: string,
  body?: unknown,
  timeoutMs?: number,
): Promise<T> {
  try {
    return await invoke<T>('invoke_backend', {
      method,
      path,
      body: body ?? null,
      ...(timeoutMs !== undefined ? { timeoutMs } : {}),
    })
  } catch (reason) {
    throw toApiError(reason)
  }
}
