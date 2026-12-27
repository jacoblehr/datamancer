import { describe, expect, it, vi } from 'vitest'
import { matchesQuery } from '../../store/paletteStore'
import { workflowCommands, type WorkflowCommandContext } from './paletteCommands'
import { matchStepTargets, stepTargets } from './stepDraftCommands'

function context(patch: Partial<WorkflowCommandContext> = {}): WorkflowCommandContext {
  return {
    runDisabledReason: null, run: vi.fn(), showData: vi.fn(), showProfile: vi.fn(), showInput: vi.fn(), showResult: vi.fn(),
    columns: ['email', 'amount'], focusedColumn: 'email', goToColumn: vi.fn(), draftStep: vi.fn(),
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

  it('opens a draft for the chosen column, and leaves Run out while it cannot run', () => {
    const ctx = context({ runDisabledReason: 'Select an input first' })
    const commands = workflowCommands(ctx)
    expect(commands.some((c) => c.id === 'wf:run')).toBe(false)
    void commands.find((c) => c.id === 'wf:step:uppercase:amount')!.run()
    expect(ctx.draftStep).toHaveBeenCalledWith({ op: 'uppercase', column: 'amount', selected: false })
  })

  it('prefers an explicit column over the selected one and over partial matches', () => {
    const targets = stepTargets(['name', 'Email', 'billing email'], 'name')
    expect(matchStepTargets(' trim ', targets)).toEqual([{ op: 'trim', column: 'name', selected: true }])
    expect(matchStepTargets(' uppercase EMAIL ', targets)).toEqual([{ op: 'uppercase', column: 'Email', selected: false }])
    expect(matchStepTargets('upper billing email', targets)).toEqual([{ op: 'uppercase', column: 'billing email', selected: false }])
    expect(matchStepTargets('trim missing', targets)).toEqual([])
  })

  it('returns all ambiguous matches without selecting one', () => {
    const targets = stepTargets(['billing email', 'shipping email'], null)
    expect(matchStepTargets('trim', targets)?.map((t) => t.column)).toEqual(['billing email', 'shipping email'])
    expect(matchStepTargets('uppercase email', targets)?.map((t) => t.column)).toEqual(['billing email', 'shipping email'])
    expect(matchStepTargets('parse', targets)?.length).toBeGreaterThan(2)
    expect(matchStepTargets('show profile', targets)).toBeNull()
    expect(matchStepTargets('dedup', targets)).toEqual([{ op: 'dedup_rows', column: '' }])
  })

  it('matches every typed word', () => {
    const text = 'Add step: Uppercase · email add step new uppercase email'
    expect(matchesQuery(text, 'uppercase email')).toBe(true)
    expect(matchesQuery(text, 'upper EMAIL')).toBe(true)
    expect(matchesQuery(text, 'uppercase amount')).toBe(false)
  })
})
