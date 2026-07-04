// ---------------------------------------------------------------------------
// Codebase / Git repository types
// ---------------------------------------------------------------------------

export type CodebaseSyncStatus = "idle" | "syncing" | "error";
export type CodebaseIndexStatus =
  | "pending"
  | "walking"
  | "summarizing"
  | "embedding"
  | "ready"
  | "failed";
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
  syncError: string;
  lastSyncedAt: string;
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

// ---------------------------------------------------------------------------
// Repository index
// ---------------------------------------------------------------------------

export type RepositoryIndexView = {
  id: number;
  branch: string;
  commitHash: string;
  status: CodebaseIndexStatus;
  error: string;
  fileCount: number;
  unitCount: number;
  modelSignature: string;
  startedAt: string;
  completedAt: string;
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

export type SearchCodeRequest = {
  query: string;
  branch?: string;
  top_k?: number;
};

export type SearchCodeResponse = {
  results: CodeUnitView[];
  status: string;
  reason: string;
};
