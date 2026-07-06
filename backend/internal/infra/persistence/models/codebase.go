package model

import "time"

// CodeRepository 存储用户注册的代码仓库元信息。
type CodeRepository struct {
	BaseModel
	UserID              uint       `gorm:"not null;index:idx_code_repositories_user_id;comment:用户ID"`
	PublicID            string     `gorm:"size:32;not null;default:'';uniqueIndex:idx_code_repositories_public_id;comment:公开仓库ID"`
	Name                string     `gorm:"size:128;not null;default:'';comment:仓库名称"`
	Description         string     `gorm:"size:512;not null;default:'';comment:仓库描述"`
	RemoteURL           string     `gorm:"size:512;not null;default:'';comment:远程仓库URL"`
	LocalPath           string     `gorm:"size:512;not null;default:'';comment:本地克隆路径"`
	SSHKeyEnc           string     `gorm:"type:text;not null;default:'';comment:AES-GCM加密的SSH私钥"`
	DefaultBranch       string     `gorm:"size:255;not null;default:'main';comment:默认分支名"`
	AllowedBranchesJSON string     `gorm:"type:text;not null;default:'[]';comment:允许索引的分支列表（JSON数组），空数组表示不限制"`
	SyncStatus          string     `gorm:"size:32;not null;default:'idle';index:idx_code_repositories_sync_status;comment:同步状态(idle/syncing/error)"`
	SyncPhase           string     `gorm:"size:32;not null;default:'';comment:同步阶段(queued/cloning/fetching/complete/failed)"`
	SyncMessage         string     `gorm:"size:255;not null;default:'';comment:同步阶段说明"`
	SyncError           string     `gorm:"size:512;not null;default:'';comment:最近同步错误信息"`
	SyncStartedAt       *time.Time `gorm:"comment:最近同步开始时间"`
	LastSyncedAt        *time.Time `gorm:"comment:最近同步时间"`
}

// TableName 指定表名。
func (CodeRepository) TableName() string {
	return "code_repositories"
}

// RepositoryIndex 存储仓库某个分支的索引快照。
type RepositoryIndex struct {
	BaseModel
	RepoID           uint       `gorm:"not null;index:idx_repository_indexes_repo_id;uniqueIndex:idx_repository_indexes_repo_branch,priority:1;comment:仓库ID"`
	Branch           string     `gorm:"size:255;not null;default:'';uniqueIndex:idx_repository_indexes_repo_branch,priority:2;comment:分支名称"`
	CommitHash       string     `gorm:"size:64;not null;default:'';comment:索引对应的commit hash"`
	IndexStatus      string     `gorm:"size:32;not null;default:'pending';index:idx_repository_indexes_status;comment:索引状态"`
	IndexError       string     `gorm:"size:512;not null;default:'';comment:索引错误信息"`
	WikiStatus       string     `gorm:"size:32;not null;default:'pending';index:idx_repository_indexes_wiki_status;comment:Wiki生成状态"`
	WikiError        string     `gorm:"size:512;not null;default:'';comment:Wiki生成错误信息"`
	SemanticStatus   string     `gorm:"size:32;not null;default:'pending';index:idx_repository_indexes_semantic_status;comment:语义检索状态"`
	SemanticError    string     `gorm:"size:512;not null;default:'';comment:语义索引错误信息"`
	FileCount        int        `gorm:"not null;default:0;comment:已索引文件数"`
	UnitCount        int        `gorm:"not null;default:0;comment:已索引代码单元数"`
	WikiPageCount    int        `gorm:"not null;default:0;comment:Wiki页面数"`
	ModelSignature   string     `gorm:"size:64;not null;default:'';comment:嵌入模型指纹"`
	WikiSourceDigest string     `gorm:"size:64;not null;default:'';comment:Wiki源码与生成配置摘要"`
	WikiPlanJSON     string     `gorm:"type:text;not null;default:'{}';comment:Wiki生成计划JSON"`
	WikiGenerator    string     `gorm:"size:64;not null;default:'';comment:Wiki生成器版本"`
	StartedAt        *time.Time `gorm:"comment:索引开始时间"`
	CompletedAt      *time.Time `gorm:"comment:索引完成时间"`
}

// TableName 指定表名。
func (RepositoryIndex) TableName() string {
	return "repository_indexes"
}

// CodeUnit 存储单个可检索的代码单元。
// embedding 列通过 applyCodebaseVectorBaseline 用 raw SQL 创建（vector(1536)）。
// 与 file_chunks 的 embedding 列遵循相同的维度对齐约定：不足 1536 维则零填充。
type CodeUnit struct {
	ID          uint      `gorm:"primaryKey;comment:主键ID"`
	IndexID     uint      `gorm:"not null;index:idx_code_units_index_id;comment:所属索引ID"`
	RepoID      uint      `gorm:"not null;index:idx_code_units_repo_id;comment:仓库ID"`
	UnitType    string    `gorm:"size:32;not null;default:'';index:idx_code_units_unit_type;comment:单元类型(file_summary/function/class/module)"`
	FilePath    string    `gorm:"size:512;not null;default:'';index:idx_code_units_file_path;comment:文件相对路径"`
	SymbolName  string    `gorm:"size:255;not null;default:'';comment:函数/类名称"`
	StartLine   int       `gorm:"not null;default:0;comment:起始行号"`
	EndLine     int       `gorm:"not null;default:0;comment:结束行号"`
	Language    string    `gorm:"size:32;not null;default:'';index:idx_code_units_language;comment:编程语言"`
	Summary     string    `gorm:"type:text;not null;default:'';comment:LLM生成的摘要(用于向量化)"`
	RawContent  string    `gorm:"type:text;not null;default:'';comment:原始代码内容"`
	TokenCount  int       `gorm:"not null;default:0;comment:估算token数"`
	ImportsJSON string    `gorm:"type:text;not null;default:'[]';comment:引用文件路径JSON数组"`
	CreatedAt   time.Time `gorm:"comment:创建时间"`
}

// TableName 指定表名。
func (CodeUnit) TableName() string {
	return "code_units"
}

// RepositoryWikiPage 存储仓库 Wiki 页面。
// embedding 列通过 applyVectorBaseline 用 raw SQL 创建（vector(1536)）。
type RepositoryWikiPage struct {
	ID             uint      `gorm:"primaryKey;comment:主键ID"`
	IndexID        uint      `gorm:"not null;index:idx_repository_wiki_pages_index_id;uniqueIndex:idx_repository_wiki_pages_index_key,priority:1;comment:所属索引ID"`
	RepoID         uint      `gorm:"not null;index:idx_repository_wiki_pages_repo_id;comment:仓库ID"`
	PageKey        string    `gorm:"size:255;not null;default:'';uniqueIndex:idx_repository_wiki_pages_index_key,priority:2;comment:页面Key"`
	ParentKey      string    `gorm:"size:255;not null;default:'';index:idx_repository_wiki_pages_parent_key;comment:父页面Key"`
	Kind           string    `gorm:"size:32;not null;default:'';index:idx_repository_wiki_pages_kind;comment:页面类型"`
	Title          string    `gorm:"size:255;not null;default:'';comment:页面标题"`
	Path           string    `gorm:"size:512;not null;default:'';index:idx_repository_wiki_pages_path;comment:关联源码路径"`
	SortOrder      int       `gorm:"not null;default:0;index:idx_repository_wiki_pages_sort_order;comment:排序"`
	Markdown       string    `gorm:"type:text;not null;default:'';comment:Markdown内容"`
	ReferencesJSON string    `gorm:"type:text;not null;default:'[]';comment:源码引用JSON数组"`
	TokenCount     int       `gorm:"not null;default:0;comment:估算token数"`
	CreatedAt      time.Time `gorm:"comment:创建时间"`
	UpdatedAt      time.Time `gorm:"comment:更新时间"`
}

func (RepositoryWikiPage) TableName() string {
	return "repository_wiki_pages"
}
