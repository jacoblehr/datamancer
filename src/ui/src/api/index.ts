import { invoke } from '@tauri-apps/api/core'

/**
 * Calls the Go backend via the Tauri `invoke_backend` command.
 * All backend HTTP requests flow through this function.
 */
export async function api<T>(
  method: 'GET' | 'POST' | 'PUT' | 'DELETE' | 'PATCH',
  path: string,
  body?: unknown,
): Promise<T> {
  return invoke<T>('invoke_backend', {
    method,
    path,
    body: body ?? null,
  })
}
