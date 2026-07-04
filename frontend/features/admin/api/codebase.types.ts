// ---------------------------------------------------------------------------
// Codebase / Git repository types
// ---------------------------------------------------------------------------

export type CodebaseSyncStatus = "idle" | "syncing" | "error";
export type CodebaseSyncPhase =
  | ""
  | "queued"
  | "cloning"
  | "fetching"
  | "complete"
  | "failed";
export type CodebaseIndexStatus =
  | "pending"
  | "walking"
  | "summarizing"
  | "embedding"
  | "ready"
  | "failed"
  | "unavailable";
export type CodebaseSemanticStatus = CodebaseIndexStatus;
export type CodebaseWikiStatus = CodebaseIndexStatus;
export type CodebaseWikiPageKind =
  | "overview"
  | "architecture"
  | "module"
  | "file";
export type CodebaseUnitType =
  | "file_summary"
  | "function"
  | "class"
  | "module";

// ---------------------------------------------------------------------------
// Repository
// ---------------------------------------------------------------------------

export type CodeRepositoryView = {
  id: string;
  name: string;
  description: string;
  remoteURL: string;
  defaultBranch: string;
  allowedBranches: string[]; // 允许索引的分支列表；空数组表示不限制
  syncStatus: CodebaseSyncStatus;
  syncPhase: CodebaseSyncPhase;
  syncMessage: string;
  syncError: string;
  syncStartedAt: string | null;
  lastSyncedAt: string | null;
  createdAt: string;
  updatedAt: string;
};

export type CreateCodeRepositoryRequest = {
  name: string;
  description?: string;
  remote_url: string;
  ssh_private_key?: string;
  default_branch?: string;
  allowed_branches?: string[];
};

export type UpdateCodeRepositoryRequest = {
  name?: string;
  description?: string;
  default_branch?: string;
  allowed_branches?: string[];
};

export type PreflightCodeRepositoryRequest = {
  remote_url: string;
  ssh_private_key?: string;
  default_branch?: string;
  allowed_branches?: string[];
};

export type PreflightCodeRepositoryResult = {
  success: boolean;
  status: string;
  errorCode: string;
  errorMessage: string;
  latencyMS: number;
  defaultBranch: string;
  branches: string[];
};

export type CodeRepositoryWire = {
  id: string;
  name: string;
  description?: string;
  remote_url?: string;
  default_branch?: string;
  allowed_branches?: string[];
  sync_status?: CodebaseSyncStatus;
  sync_phase?: CodebaseSyncPhase;
  sync_message?: string;
  sync_error?: string;
  sync_started_at?: string | null;
  last_synced_at?: string | null;
  created_at?: string;
  updated_at?: string;
};

// ---------------------------------------------------------------------------
// Repository index
// ---------------------------------------------------------------------------

export type RepositoryIndexView = {
  id: number;
  branch: string;
  commitHash: string;
  status: CodebaseIndexStatus;
  error: string;
  wikiStatus: CodebaseWikiStatus;
  wikiError: string;
  semanticStatus: CodebaseSemanticStatus;
  semanticError: string;
  fileCount: number;
  unitCount: number;
  wikiPageCount: number;
  modelSignature: string;
  startedAt: string;
  completedAt: string;
};

export type RepositoryIndexWire = {
  id: number;
  branch: string;
  commit_hash?: string;
  status: CodebaseIndexStatus;
  error?: string;
  wiki_status?: CodebaseWikiStatus;
  wiki_error?: string;
  semantic_status?: CodebaseSemanticStatus;
  semantic_error?: string;
  file_count?: number;
  unit_count?: number;
  wiki_page_count?: number;
  model_signature?: string;
  started_at?: string | null;
  completed_at?: string | null;
};

export type TriggerIndexRequest = {
  branch: string;
};

// ---------------------------------------------------------------------------
// Code unit / search
// ---------------------------------------------------------------------------

export type CodeUnitView = {
  filePath: string;
  symbolName: string;
  unitType: CodebaseUnitType;
  startLine: number;
  endLine: number;
  language: string;
  summary: string;
  rawContent: string;
  score: number;
};

export type CodeUnitWire = {
  file_path?: string;
  symbol_name?: string;
  unit_type?: CodebaseUnitType;
  start_line?: number;
  end_line?: number;
  language?: string;
  summary?: string;
  raw_content?: string;
  score?: number;
};

export type WikiPageView = {
  pageKey: string;
  parentKey: string;
  kind: CodebaseWikiPageKind;
  title: string;
  path: string;
  sortOrder: number;
  markdown: string;
  referencesJSON: string;
  score: number;
  createdAt: string;
  updatedAt: string;
};

export type WikiPageWire = {
  page_key?: string;
  parent_key?: string;
  kind?: CodebaseWikiPageKind;
  title?: string;
  path?: string;
  sort_order?: number;
  markdown?: string;
  references_json?: string;
  score?: number;
  created_at?: string;
  updated_at?: string;
};

export type WikiPagesResponse = {
  index: RepositoryIndexView;
  pages: WikiPageView[];
};

export type WikiPagesWireResponse = {
  index?: RepositoryIndexWire;
  pages?: WikiPageWire[];
};

export type SearchCodeRequest = {
  query: string;
  branch?: string;
  top_k?: number;
};

export type SearchCodeResponse = {
  mode: "semantic" | "keyword" | "";
  results: CodeUnitView[];
  wikiResults: WikiPageView[];
  codeResults: CodeUnitView[];
  status: string;
  reason: string;
};

export type SearchCodeWireResponse = {
  mode?: "semantic" | "keyword";
  results?: CodeUnitWire[];
  wiki_results?: WikiPageWire[];
  code_results?: CodeUnitWire[];
  status?: string;
  reason?: string;
};

export type PreflightCodeRepositoryWireResult = {
  success?: boolean;
  status?: string;
  error_code?: string;
  error_message?: string;
  latency_ms?: number;
  default_branch?: string;
  branches?: string[];
};
