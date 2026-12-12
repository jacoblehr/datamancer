import { api } from './index'

/** One proposed step, or one point left for the user to decide. */
export interface DraftItem {
  name?: string
  column?: string
  op?: string
  reason: string
  /** The step as the workflow editor saves it. Present on steps only. */
  config?: Record<string, unknown>
  /** Written with enabled: false in the recipe: the scan cannot judge it safe. */
  disabled?: boolean
}

export interface RecipeIssue {
  step?: number
  stepId?: string
  field?: string
  message: string
}

export interface RecipeReport {
  valid: boolean
  name?: string
  steps: number
  errors: RecipeIssue[]
  warnings: RecipeIssue[]
}

/** A recipe drafted from a dataset's issue scan. No model; no cell values. */
export interface RecipeDraft {
  recipe: string
  steps: DraftItem[]
  disabled: DraftItem[]
  review: DraftItem[]
  validation: RecipeReport
}

export const recipeApi = {
  /** Draft steps from the dataset's issue scan. Changes nothing. */
  generate(datasetId: string): Promise<RecipeDraft> {
    return api('POST', `/datasets/${datasetId}/generate-recipe`)
  },

  /** Check recipe YAML per step, without data. */
  validate(recipe: string): Promise<RecipeReport> {
    return api('POST', '/recipes/validate', { recipe })
  },
}
