import { describe, expect, it } from 'vitest'
import { datasetsDir } from './projectFolders'
import type { Project } from '../types'

const project = (directory: string) => ({ id: 'p', name: 'P', directory, createdAt: '', updatedAt: '' }) as Project

describe('datasetsDir', () => {
  it('is the datasets folder inside the project root', () => {
    expect(datasetsDir(project('/home/a/Datamancer/Orders'))).toBe('/home/a/Datamancer/Orders/datasets')
    expect(datasetsDir(project('/home/a/Orders/'))).toBe('/home/a/Orders/datasets')
    expect(datasetsDir(project('C:\\Users\\a\\Orders'))).toBe('C:\\Users\\a\\Orders\\datasets')
  })
  it('is undefined without a project folder', () => {
    expect(datasetsDir(null)).toBeUndefined()
    expect(datasetsDir(project(''))).toBeUndefined()
  })
})
