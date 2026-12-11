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
  nullCount: number
  uniqueCount: number
  sampleValues?: string[]
}

export type Row = Record<string, unknown>

export interface Dataset {
  id: string
  name: string
  columns: Column[]
  rows?: Row[]
  rowCount: number
  createdAt: string
  sourceId?: string
  meta?: Record<string, string>
}

export type DatasetSourceType = 'file' | 'sqlite' | 'parquet' | 'mysql' | 'postgres'

export interface DatasetSource {
  type: DatasetSourceType
  filePath?: string
  dsn?: string
  table?: string
  query?: string
  name?: string
}

export interface PagedRows {
  rows: Row[]
  total: number
  offset: number
  limit: number
}

// ─── Workflow ────────────────────────────────────────────────────────────────

export type StepType =
  | 'import'
  | 'transform'
  | 'analysis'
  | 'visual'
  | 'script'
  | 'export'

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
  role?: string
}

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

export interface OutputContract {
  id: string
  name: string
  schema: ColumnContract[]
}

export interface Workflow {
  id: string
  projectId?: string
  name: string
  version: number
  inputContracts: InputContract[]
  steps: WorkflowStep[]
  outputContracts: OutputContract[]
  createdAt: string
  updatedAt: string
}

// ─── Project ─────────────────────────────────────────────────────────────────

export interface Project {
  id: string
  name: string
  directory: string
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
  before: Dataset
  after: Dataset
  summary: DiffSummary
}

// ─── Profiler / Issues ───────────────────────────────────────────────────────

export type IssueSeverity = 'info' | 'warning' | 'error'

export type IssueType =
  | 'invalid_email'
  | 'mixed_date_formats'
  | 'inconsistent_enum'
  | 'high_null_rate'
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
  sampled?: boolean
  sampleRows?: number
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

export interface ColumnMapping {
  expectedName: string
  actualName: string
  confidence: number
  reason: string
  typeMismatch: boolean
  missing: boolean
}

export interface DriftWarning {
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
  | 'plan'
  | 'preview'
  | 'execute'
  | 'commit'
  | 'analyze'
  | 'publish'

export type ArtifactType =
  | 'table'
  | 'column'
  | 'chart'
  | 'analysis'
  | 'diff'
  | 'file'
  | 'logs'

export interface Artifact {
  id: string
  runId: string
  stepId: string
  type: ArtifactType
  name: string
  path?: string
  createdAt: string
  meta?: Record<string, unknown>
}

export interface RunMetrics {
  rowsIn: number
  rowsOut: number
  rowsChanged: number
  duration: number
  cacheHits: number
}

export interface Run {
  id: string
  workflowId: string
  status: RunStatus
  phase: RunPhase
  inputFiles: Record<string, string>
  binding?: InputBinding
  artifacts?: Artifact[]
  metrics: RunMetrics
  error?: string
  startedAt: string
  finishedAt?: string
}

// ─── Compute graph (nodes + edges) ───────────────────────────────────────────

export type NodeType =
  | 'import'
  | 'excel_import'
  | 'transform'
  | 'derived_column'
  | 'analysis'
  | 'visual'
  | 'diff'
  | 'script'
  | 'script_typescript'
  | 'http'
  | 'export'
  | 'binding'

export type RuntimeKind =
  | 'duckdb'
  | 'dsl'
  | 'deno'
  | 'http'
  | 'chart'
  | 'excel'
  | 'export'

export type NodeState =
  | 'idle'
  | 'dirty'
  | 'running'
  | 'done'
  | 'failed'
  | 'stale'
  | 'cache_hit'
  | 'draft'
  | 'validated'
  | 'planned'
  | 'queued'
  | 'succeeded'
  | 'cancelled'
  | 'committed'
  | 'skipped'

export interface ComputeNode {
  id: string
  workflowId: string
  type: NodeType
  name: string
  runtime: RuntimeKind
  specJson?: unknown
  state: NodeState
  cacheKey?: string
  createdAt: string
  updatedAt: string
}

export type EdgeKind = 'data' | 'control' | 'permission' | 'view'

export interface NodeEdge {
  fromNodeId: string
  toNodeId: string
  kind: EdgeKind
}

export interface WorkflowGraph {
  workflowId: string
  nodes: ComputeNode[]
  edges: NodeEdge[]
}

export interface PlannedNode {
  node: ComputeNode
  order: number
  reasons?: string[]
}

export interface PlanWarning {
  code: string
  message: string
  nodeId?: string
}

export interface ExecutionPlan {
  workflowId: string
  steps: PlannedNode[]
  warnings?: PlanWarning[]
}

// ─── TypeScript script spec ───────────────────────────────────────────────────

export interface PermissionSpec {
  networkHosts?: string[]
  readPaths?: string[]
  writePaths?: string[]
  secrets?: string[]
  allowRun?: boolean
  timeoutMs?: number
  memoryMb?: number
}

export interface TypeScriptScriptSpec {
  code: string
  mode: 'row' | 'table' | 'run'
  input_artifact_ids?: string[]
  output_name: string
  permissions?: PermissionSpec
  timeout_ms?: number
}

// ─── Runtime validation / execution results ───────────────────────────────────

export interface ValidationResult {
  valid: boolean
  errors?: string[]
}

export interface ExecutionResult {
  success: boolean
  artifactId?: string
  logs?: string[]
  error?: {
    code: string
    message: string
    recoverable?: boolean
  }
}

export interface ExecutionEvent {
  type: string
  payload: string
  createdAt: string
}

