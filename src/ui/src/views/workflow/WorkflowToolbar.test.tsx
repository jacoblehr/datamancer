import { describe, expect, it } from 'vitest'
import { renderToStaticMarkup } from 'react-dom/server'
import { WorkflowToolbar } from './WorkflowToolbar'
import type { PanelMode } from './workbenchModes'

function toolbar(mode: PanelMode) {
  return renderToStaticMarkup(<WorkflowToolbar name="Orders" mode={mode} inspector={null} running={false} bindingBusy={false}
    runDisabledReason={null} onRename={async () => {}} onShowView={() => {}} onInspectorChange={() => {}} onRun={() => {}} />)
}

describe('WorkflowToolbar', () => {
  it('keeps Data selected while a step is edited', () => {
    expect(toolbar('transform')).toMatch(/aria-selected="true"[^>]*>(?:(?!<\/button>).)*Data/)
    expect(toolbar('profile')).not.toMatch(/aria-selected="true"[^>]*>(?:(?!<\/button>).)*Data/)
  })
})
