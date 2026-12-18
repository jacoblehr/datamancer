import { describe, expect, it, vi } from 'vitest'
import { matchesQuery } from '../../store/paletteStore'
import { workflowCommands, type WorkflowCommandContext } from './paletteCommands'

function context(patch: Partial<WorkflowCommandContext> = {}): WorkflowCommandContext {
  return {
    runDisabledReason: null, run: vi.fn(), showData: vi.fn(), showProfile: vi.fn(), showInput: vi.fn(), showResult: vi.fn(),
    columns: ['email', 'amount'], focusedColumn: 'email', goToColumn: vi.fn(), addColumnStep: vi.fn(), addDedupStep: vi.fn(),
    ...patch,
  }
}

describe('workflow palette commands', () => {
  it('offers run, views, and the selected column first, with the rest found by typing', () => {
    const commands = workflowCommands(context())
    expect(commands.map((c) => c.id).slice(0, 5)).toEqual(['wf:run', 'wf:data', 'wf:profile', 'wf:input', 'wf:result'])
    const trimEmail = commands.find((c) => c.id === 'wf:step:trim:email')!
    expect(trimEmail.searchOnly).toBe(false)
    expect(commands.find((c) => c.id === 'wf:step:trim:amount')!.searchOnly).toBe(true)
    expect(commands.find((c) => c.id === 'wf:column:amount')!.searchOnly).toBe(true)
  })

  it('adds the chosen step for its column, and leaves Run out while it cannot run', () => {
    const ctx = context({ runDisabledReason: 'Select an input first' })
    const commands = workflowCommands(ctx)
    expect(commands.some((c) => c.id === 'wf:run')).toBe(false)
    void commands.find((c) => c.id === 'wf:step:uppercase:amount')!.run()
    expect(ctx.addColumnStep).toHaveBeenCalledWith('uppercase', 'amount')
  })

  it('matches every typed word', () => {
    const text = 'Add step: Uppercase · email add step new uppercase email'
    expect(matchesQuery(text, 'uppercase email')).toBe(true)
    expect(matchesQuery(text, 'upper EMAIL')).toBe(true)
    expect(matchesQuery(text, 'uppercase amount')).toBe(false)
  })
})
