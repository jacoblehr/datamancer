// ─────────────────────────────────────────────────────────────────────────────
// Domain types — mirror Go backend domain package.
// ─────────────────────────────────────────────────────────────────────────────

export type ColumnType =
  | 'string'
  | 'integer'
  | 'float'
  | 'boolean'
  | 'date'
  | 'json'
  | 'unknown'

export interface Column {
  name: string
  type: ColumnType
  /** Stored engine type, e.g. DECIMAL(10,2) or TIMESTAMP, when known. */
  dbType?: string
  nullCount: number
  uniqueCount: number
  sampleValues?: string[]
}

export type Row = Record<string, unknown>

export interface Dataset {
  id: string
  name: string
  columns: Column[]
  rowCount: number
  createdAt: string
  projectId?: string
  sourceId?: string
  /** Where the dataset was imported from (file path or database query). */
  source?: DatasetSource
  meta?: Record<string, string>
}

/** A bounded page of rows held in memory, such as a transform preview. */
export interface RowSet {
  id?: string
  name: string
  columns: Column[]
  rows: Row[]
  rowCount: number
}

export type DatasetSourceType = 'file' | 'sqlite' | 'parquet'

export interface ImportOptions {
  sheet?: string
  delimiter?: string
  encoding?: string
  headerRow?: number
}

export interface DatasetSource {
  type: DatasetSourceType
  filePath?: string
  dsn?: string
  table?: string
  query?: string
  name?: string
  import?: ImportOptions
  /** Database exports: replace (default), append, or upsert by keys. */
  mode?: 'replace' | 'append' | 'upsert'
  keys?: string[]
}

export interface PagedRows {
  rows: Row[]
  total: number
  offset: number
  limit: number
}

export interface CompareOneSidedColumn {
  name: string
  side: 'expected' | 'actual'
}

export interface CompareSummary {
  stepId: string
  previousRunId?: string
  expectedRows: number
  actualRows: number
  expectedUniqueKeys: number
  actualUniqueKeys: number
  expectedDuplicateKeys: number
  actualDuplicateKeys: number
  expectedNullKeys: number
  actualNullKeys: number
  matched: number
  discrepant: number
  missing: number
  unexpected: number
  tolerated: number
  fieldsCompared: number
  keyColumns?: string[]
  comparedFields?: string[]
  excludedColumns?: CompareOneSidedColumn[]
  oneSidedColumns?: CompareOneSidedColumn[]
  failOn?: string[]
  gateFailed?: boolean
}

export interface FindingRow extends Row {
  category?: string
  fieldResult?: string
  field?: string
  expected?: unknown
  actual?: unknown
  delta?: unknown
  tolerance?: unknown
  reason?: string
  rowCount?: number
  expectedRowIds?: string[]
  actualRowIds?: string[]
  expectedRawKey?: string
  actualRawKey?: string
  expectedType?: string
  actualType?: string
}

export interface FindingsPage {
  rows: FindingRow[]
  total: number
  offset: number
  limit: number
}

export interface FindingsResponse {
  summary: CompareSummary
  page: FindingsPage
}

export interface SourceRow extends Row {
  [column: string]: unknown
}

export interface SourceRowsResponse {
  rows: Record<string, SourceRow>
  absent?: string[]
  omitted?: string[]
  totals: { expected: number; actual: number }
  trace?: {
    expectedColumn: string
    actualColumn: string
    expectedExpression?: string
    actualExpression?: string
    absolute: number
    relative: number
  }
}

/** One grid column filter; `values` (when `hasValues`) are compared as text. */
export interface GridFilter {
  column: string
  hasValues?: boolean
  values?: string[]
  /** Also keep blank cells (null or empty). */
  blank?: boolean
  condition?: string
}

/** Search, filters and sort applied to a whole dataset by the backend. */
export interface GridQuery {
  search?: string
  filters?: GridFilter[]
  sortColumn?: string
  sortDirection?: 'asc' | 'desc'
  offset: number
  limit: number
}

export interface GridPage {
  rows: Row[]
  /** Each row's zero-based position in the unfiltered dataset. */
  rowIndexes: number[]
  total: number
}

// ─── Workflow ────────────────────────────────────────────────────────────────

/** Every saved step is a transform. */
export type StepType = 'transform'

export type StepConfig = Record<string, unknown>

export interface WorkflowStep {
  id: string
  type: StepType
  name: string
  enabled: boolean
  config: StepConfig
  position: number
}

export interface ColumnContract {
  name: string
  aliases?: string[]
  type: ColumnType
  required: boolean
  /** Drift checks: '' tracks values and statistics, 'stats' skips value tracking (free text), 'ignore' skips the column. */
  drift?: DriftPolicy
  /** Fail the run when steps empty more values than this in the column. */
  maxEmptied?: number
  role?: string
}

export type DriftPolicy = '' | 'stats' | 'ignore'

/** Key of the primary input in Workflow.selectedInputs. */
export const SELECTED_PRIMARY_INPUT = '_primary'

export interface SchemaFingerprint {
  names: string[]
  tokens: string[]
  patterns: Record<string, string>
}

export interface InputContract {
  id: string
  name: string
  required: boolean
  schema: ColumnContract[]
  fingerprint: SchemaFingerprint
}


/**
 * Where in a workflow to look at the data: the raw input, the input to a step
 * (what its preview runs on), the output of a step, or the final result.
 */
export type StepCursor =
  | { kind: 'input' }
  | { kind: 'before'; stepId: string }
  | { kind: 'through'; stepId: string }
  | { kind: 'end' }

export interface MaterializeResult {
  dataset: Dataset
  /** Enabled steps applied to reach the cursor. */
  applied: number
  /** Enabled steps in the workflow. */
  total: number
  /** The input was mapped through the workflow's input contract first. */
  bound: boolean
  /** Full-snapshot count when this cursor ends on a replace_from_input step. */
  replacementRowsChanged?: number
  /** The first rule the data shown does not pass. */
  failedCheck?: { stepId: string; stepName: string }
}

export interface ReplacementDraft {
  stepId?: string
  insertAt?: number
  config: {
    op: 'replace_from_input'
    column: string
    params: { input: string; key: string; value: string }
  }
}

export interface Publication {
  runId: string
  path: string
  time: string
}

/** Whether the workflow's latest run may be published, as the backend judges it. */
export interface PublishState {
  state: 'never_run' | 'running' | 'rejected' | 'failed' | 'cancelled' | 'stale' | 'unavailable' | 'unknown' | 'ready' | 'published'
  reason?: string
  runId?: string
  runStartedAt?: string
  lastPublished?: Publication
}

export interface Workflow {
  id: string
  projectId?: string
  name: string
  version: number
  inputContracts: InputContract[]
  steps: WorkflowStep[]
  /** Datasets last selected for each input (primary under SELECTED_PRIMARY_INPUT). */
  selectedInputs?: Record<string, string>
  /** The workflow's recipe file in <project>/workflows; the file is the workflow. */
  recipePath?: string
  /** Why the recipe file could not be read, when listed. */
  recipeError?: string
  /** Fingerprint of the current recipe; a run whose provenance differs ran an earlier recipe. */
  recipeSha256?: string
  createdAt: string
  updatedAt: string
}

// ─── Project ─────────────────────────────────────────────────────────────────

export interface Project {
  id: string
  name: string
  /** The project folder; it holds workflows/ (recipe files) and datasets/ (data files). */
  directory: string
  /** Sample pack ID when the project was installed from a sample. */
  sample?: string
  createdAt: string
  updatedAt: string
}

// ─── Transform ───────────────────────────────────────────────────────────────

export type TransformOp =
  | 'trim'
  | 'lowercase'
  | 'uppercase'
  | 'titlecase'
  | 'parse_date'
  | 'parse_number'
  | 'parse_currency'
  | 'parse_json'
  | 'parse_boolean'
  | 'extract_domain'
  | 'extract_regex'
  | 'split'
  | 'replace'
  | 'map_enum'
  | 'fill_null'
  | 'validate_email'
  | 'validate_url'
  | 'validate_regex'
  | 'derived'
  | 'filter_rows'
  | 'dedup_rows'
  | 'sort_rows'
  | 'slice_rows'
  | 'sql'
  | 'join'
  | 'union'
  | 'compare'
  | 'replace_from_input'
  | 'select_columns'
  | 'rename_columns'
  | 'cast'
  | 'aggregate'
  | 'assert'

export interface TransformSpec {
  /** Source column name. Used for 'derived' op and single-column transforms. */
  column: string
  /**
   * When set, the same op is applied to each column in-place.
   * Takes precedence over `column`. OutputColumn is ignored for multi-column transforms.
   */
  columns?: string[]
  op: TransformOp
  params?: Record<string, unknown>
  outputColumn?: string
}

export interface ColumnDiff {
  name: string
  typeBefore: ColumnType
  typeAfter: ColumnType
  nullsBefore: number
  nullsAfter: number
  uniquesBefore: number
  uniquesAfter: number
  parseFailures?: number
}

export interface DiffSummary {
  totalRows: number
  changedRows: number
  addedRows: number
  removedRows: number
  columnDiffs: ColumnDiff[]
  warnings?: string[]
}

export interface DiffResult {
  before: RowSet
  after: RowSet
  /** Sampled input rows a dedup, filter or slice leaves out. */
  removed?: RowSet
  summary: DiffSummary
  /** Set for an assert step: the rule's result over the whole input. */
  check?: CheckPreview
}

/** A data-quality rule's result before it is saved. Rows count the failing rows. */
export interface CheckPreview {
  passes: boolean
  summary?: string
  check: string
  columns?: string[]
  rows: number
}

// ─── Profiler / Issues ───────────────────────────────────────────────────────

export type IssueSeverity = 'info' | 'warning' | 'error'

export type IssueType =
  | 'invalid_email'
  | 'mixed_date_formats'
  | 'inconsistent_enum'
  | 'blank_values'
  | 'duplicate_rows'
  | 'leading_trailing_whitespace'
  | 'mixed_types'
  | 'suspicious_outlier'

export interface SuggestedFix {
  label: string
  columnName: string
  op: TransformOp
  params?: Record<string, unknown>
}

export interface Issue {
  id: string
  datasetId: string
  column?: string
  type: IssueType
  severity: IssueSeverity
  message: string
  affectedRows: number
  sampleValues?: string[]
  suggestedFix?: SuggestedFix
}

export interface DetectedPattern {
  pattern: string
  coverage: number
}

export interface DistributionBin {
  label: string
  count: number
}

export interface TopValue {
  value: string
  count: number
  pct: number
}

export interface StringLengthStats {
  min: number
  max: number
  avg: number
  p50: number
}

export interface ColumnProfile {
  name: string
  inferredType: ColumnType
  nullRate: number
  nullCount: number
  /** Blank is null, empty or whitespace-only, so these include the nulls. */
  blankCount: number
  blankRate: number
  uniqueRate: number
  patterns?: DetectedPattern[]
  distribution?: DistributionBin[]
  min?: unknown
  max?: unknown
  mean?: number
  stdDev?: number
  median?: number
  q1?: number
  q3?: number
  p5?: number
  p95?: number
  topValues?: TopValue[]
  stringLengthStats?: StringLengthStats
}

export interface Profile {
  datasetId: string
  totalRows?: number
  columnProfiles: ColumnProfile[]
  issues: Issue[]
  duplicateRows: number
  candidateKeys?: string[]
}

// ─── Binding ─────────────────────────────────────────────────────────────────

export type BindingStatus = 'ready' | 'needs_review' | 'blocked'
export type DriftKind =
  | 'null_rate_change'
  | 'new_enum_values'
  | 'type_change'
  | 'distribution_change'
  | 'row_count_change'
  | 'column_added'
  | 'column_removed'

export interface ColumnMapping {
  expectedName: string
  actualName: string
  confidence: number
  reason: string
  typeMismatch: boolean
  missing: boolean
  /** A missing column no enabled step reads; the run goes on without it. */
  unused?: boolean
  /** A missing column that is not required; the run fills it with empty values. */
  filledEmpty?: boolean
  /** The steps that need a missing column. */
  usedBy?: string[]
}

export interface DriftWarning {
  inputId?: string
  column: string
  kind: DriftKind
  before: unknown
  after: unknown
  message: string
}

export interface InputBinding {
  datasetId: string
  problems?: string[]
  contractId: string
  columnMappings: ColumnMapping[]
  confidence: number
  status: BindingStatus
  driftWarnings?: DriftWarning[]
  /** Input columns the workflow did not expect. */
  newColumns?: string[]
}

// ─── Run ─────────────────────────────────────────────────────────────────────

export type RunStatus =
  | 'pending'
  | 'running'
  | 'succeeded'
  | 'failed'
  | 'cancelled'

export type RunPhase =
  | 'parse'
  | 'validate'
  | 'execute'
  | 'publish'

export interface RunMetrics {
  rowsIn: number
  rowsOut: number
  duration: number
}

export interface RunReferenceInput {
  binding: InputBinding
  datasetId?: string
  stats?: InputStats
  compared: boolean
}

export interface Run {
  id: string
  workflowId: string
  status: RunStatus
  phase: RunPhase
  inputFiles: Record<string, string>
  binding?: InputBinding
  provenance?: { recipeSha256: string; engine: string; snapshots?: Record<string, string> }
  replayedFrom?: string
  checkFailure?: { stepId: string; stepName: string; check: string; summary: string; snapshotId: string; columns?: string[]; rows?: number; laterChecks?: number }
  /** The snapshot a successful run published. */
  outputDatasetId?: string
  metrics: RunMetrics
  error?: string
  startedAt: string
  finishedAt?: string
  /** Canonical (bound) input the steps ran on. */
  inputDatasetId?: string
  inputStats?: InputStats
  referenceInputs?: Record<string, RunReferenceInput>
  /** Changes since the previous successful run of this workflow. */
  drift?: DriftWarning[]
  /** Columns the previous output had and this one lacks, because the input no longer has them. */
  droppedColumns?: string[]
  compareSummaries?: Record<string, CompareSummary>
  /** What each executed step did: rows in/out and values that became empty. */
  stepMetrics?: StepMetrics[]
  previousRunId?: string
}

export interface StepMetrics {
  stepId: string
  name: string
  op: string
  rowsIn: number
  rowsOut: number
  /** Per column: values present before the step and empty after it. */
  newNulls?: Record<string, number>
  /** A compare step's reference_steps: values they emptied, per column. */
  referenceNewNulls?: Record<string, number>
}

/** One automated attempt of a watched folder. */
export interface AutomationEvent {
  at: string
  file?: string
  runId?: string
  status: 'succeeded' | 'failed' | 'needs_review' | 'drift' | 'check_failed' | 'skipped' | 'queued' | 'running' | 'interrupted'
  message?: string
  output?: string
  /** Unused columns the file lacked; the run went on without them. */
  leftOut?: string[]
  /** Columns the file lacked and the run filled with empty values. */
  filledEmpty?: string[]
}

export interface AutomationJob {
  id: string
  state: 'queued' | 'running' | 'interrupted' | 'succeeded' | 'needs_review' | 'failed'
  attempts: number
  event: AutomationEvent
}

export interface InboxApproval {
  runId: string
  mappings: Record<string, ColumnMapping[]>
  saveAliases: boolean
}

/** A workflow's watched folder, with its pending files. */
export interface Automation {
  workflowId: string
  enabled: boolean
  folder: string
  pattern?: string
  outputPath?: string
  failOnDrift?: boolean
  lastCheck: string
  history?: AutomationEvent[]
  jobs?: AutomationJob[]
  /** Omitted when statusError is set. */
  pending?: number
  /** Why the folder or job status could not be read. */
  statusError?: string
}

export interface AutomationSettings {
  enabled: boolean
  folder: string
  pattern: string
  outputPath: string
  failOnDrift: boolean
  runExisting?: boolean
}

/** A built-in sample pack offered in the gallery. */
export interface SamplePack {
  id: string
  projectName: string
  summary: string
}

export interface SampleProject {
  project: Project
  workflows: Workflow[]
  datasets: Dataset[]
  /** Directory holding the sample's data files. */
  dir: string
}

/** Per-input statistics recorded by a run, compared between runs for drift. */
export interface InputStats {
  rows: number
  columns?: ColumnStats[]
}

export interface ColumnStats {
  name: string
  type: ColumnType
  nulls: number
  distinct: number
  /** Value set of low-cardinality columns. */
  values?: string[]
  mean?: number
  stdDev?: number
  min?: number
  max?: number
}

/** The latest run of a workflow, for project overviews. */
export interface RunBrief {
  id: string
  status: RunStatus
  startedAt: string
  rowsOut: number
  drift: number
  emptied: number
  error?: string
  input?: string
  /** Failed only because a compare gate held back output: the comparison found blockers. */
  blocked?: boolean
  /** The workflow has been edited since this run. */
  recipeChanged?: boolean
}

export interface WorkflowHealth {
  id: string
  name: string
  steps: number
  runs: number
  lastRun?: RunBrief
}

export interface ProjectOverview {
  projectId: string
  datasets: number
  workflows: WorkflowHealth[]
}
