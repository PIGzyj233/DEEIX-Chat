package codebase

import "time"

// IndexStatus 表示仓库索引的当前状态。
type IndexStatus string

const (
	IndexStatusPending     IndexStatus = "pending"
	IndexStatusWalking     IndexStatus = "walking"
	IndexStatusSummarizing IndexStatus = "summarizing"
	IndexStatusEmbedding   IndexStatus = "embedding"
	IndexStatusReady       IndexStatus = "ready"
	IndexStatusFailed      IndexStatus = "failed"
	IndexStatusUnavailable IndexStatus = "unavailable"
)

// WikiPageKind 标识代码库 Wiki 页面类型。
type WikiPageKind string

const (
	WikiPageKindOverview     WikiPageKind = "overview"
	WikiPageKindArchitecture WikiPageKind = "architecture"
	WikiPageKindModule       WikiPageKind = "module"
	WikiPageKindFile         WikiPageKind = "file"
)

// UnitType 标识代码单元的类型。
type UnitType string

const (
	UnitTypeFileSummary UnitType = "file_summary"
	UnitTypeFunction    UnitType = "function"
	UnitTypeClass       UnitType = "class"
	UnitTypeModule      UnitType = "module"
)

// SyncStatus 表示仓库的 git 同步状态。
const (
	SyncStatusIdle    = "idle"
	SyncStatusSyncing = "syncing"
	SyncStatusError   = "error"
)

// SyncPhase 表示同步任务所处的后端阶段。
const (
	SyncPhaseQueued   = "queued"
	SyncPhaseCloning  = "cloning"
	SyncPhaseFetching = "fetching"
	SyncPhaseComplete = "complete"
	SyncPhaseFailed   = "failed"
)

// CodeRepository 追踪用户注册的远程 git 仓库。
type CodeRepository struct {
	ID              uint
	UserID          uint
	PublicID        string
	Name            string
	Description     string
	RemoteURL       string
	LocalPath       string
	SSHKeyEnc       string // AES-GCM 加密的 SSH 私钥内容，空字符串表示使用系统默认 SSH 配置
	DefaultBranch   string
	AllowedBranches []string // 允许索引的分支列表；空切片表示不限制
	SyncStatus      string
	SyncPhase       string
	SyncMessage     string
	SyncError       string
	SyncStartedAt   *time.Time
	LastSyncedAt    *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// RepositoryIndex 表示某个分支的完整索引快照。
type RepositoryIndex struct {
	ID               uint
	RepoID           uint
	RepoPublicID     string
	Branch           string
	CommitHash       string
	IndexStatus      IndexStatus
	IndexError       string
	WikiStatus       IndexStatus
	WikiError        string
	SemanticStatus   IndexStatus
	SemanticError    string
	FileCount        int
	UnitCount        int
	WikiPageCount    int
	ModelSignature   string // 嵌入模型指纹，用于 stale 检测
	WikiSourceDigest string
	WikiPlanJSON     string
	WikiGenerator    string
	StartedAt        *time.Time
	CompletedAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// CodeUnit 是仓库索引中一个可检索的最小单元（文件摘要 / 函数 / 类）。
type CodeUnit struct {
	ID          uint
	IndexID     uint
	RepoID      uint
	UnitType    UnitType
	FilePath    string // 仓库内相对路径，如 backend/internal/application/rag/service.go
	SymbolName  string // 函数/类名，file_summary 时为空
	StartLine   int
	EndLine     int
	Language    string
	Summary     string // LLM 生成的摘要，用于向量化；若未启用 LLM 摘要则存储原始代码片段
	RawContent  string // 原始代码内容，注入 LLM 上下文时使用
	TokenCount  int
	ImportsJSON string // JSON 数组，记录该单元引用的其他文件路径
	CreatedAt   time.Time
}

// RepositoryWikiPage 存储代码库 Wiki 的一个 Markdown 页面。
type RepositoryWikiPage struct {
	ID             uint
	IndexID        uint
	RepoID         uint
	PageKey        string
	ParentKey      string
	Kind           WikiPageKind
	Title          string
	Path           string
	SortOrder      int
	Markdown       string
	ReferencesJSON string
	TokenCount     int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// RepositoryWikiPageSearchResult 包装 Wiki 页面和检索分数。
type RepositoryWikiPageSearchResult struct {
	RepositoryWikiPage
	Similarity float32
}

// CodeUnitSearchResult 包装代码单元及其检索相似度分数。
type CodeUnitSearchResult struct {
	CodeUnit
	Similarity float32
}

// CodeRepositoryPatch 描述仓库元信息的局部更新。
type CodeRepositoryPatch struct {
	Name            *string
	Description     *string
	DefaultBranch   *string
	AllowedBranches *[]string // nil 表示不修改；指向空切片表示清空限制
}

// RetrieveCodeInput 定义代码库 RAG 检索输入。
type RetrieveCodeInput struct {
	UserID  uint
	IndexID uint
	Query   string
	TopK    int
}

// RetrieveCodeResult 汇总代码检索结果和诊断信息。
type RetrieveCodeResult struct {
	Mode      string // semantic | keyword
	WikiPages []RepositoryWikiPageSearchResult
	Units     []CodeUnitSearchResult
	Status    string // hit | empty | low_score | error | unavailable | degraded
	Reason    string
	Cached    bool
}
