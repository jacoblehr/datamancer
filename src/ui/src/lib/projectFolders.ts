import type { Project } from '../types'

/** The project's data folder, where file dialogs for its data open. */
export function datasetsDir(project: Project | null | undefined): string | undefined {
  if (!project?.directory) return undefined
  const sep = project.directory.includes('\\') && !project.directory.includes('/') ? '\\' : '/'
  return `${project.directory.replace(/[\\/]+$/, '')}${sep}datasets`
}
