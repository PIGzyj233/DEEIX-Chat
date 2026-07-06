package repository

import (
	"context"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
)

// CodebaseRepository 封装代码仓库的全部持久化能力。
type CodebaseRepository interface {
	// ── 仓库 CRUD ──

	CreateCodeRepository(ctx context.Context, item *domaincodebase.CodeRepository) error
	ListCodeRepositories(ctx context.Context, userID uint, offset, limit int) ([]domaincodebase.CodeRepository, int64, error)
	GetCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string) (*domaincodebase.CodeRepository, error)
	UpdateCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string, patch domaincodebase.CodeRepositoryPatch) (*domaincodebase.CodeRepository, error)
	BeginCodeRepositorySync(ctx context.Context, repoID uint, phase string, message string) (bool, error)
	UpdateCodeRepositorySyncState(ctx context.Context, repoID uint, status string, phase string, message string, syncErr string, markSynced bool) error
	DeleteCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string) error

	// ── 索引 CRUD ──

	CreateRepositoryIndex(ctx context.Context, item *domaincodebase.RepositoryIndex) error
	UpsertRepositoryIndex(ctx context.Context, item *domaincodebase.RepositoryIndex) error
	GetRepositoryIndex(ctx context.Context, repoID uint, branch string) (*domaincodebase.RepositoryIndex, error)
	GetRepositoryIndexByID(ctx context.Context, indexID uint) (*domaincodebase.RepositoryIndex, error)
	ListRepositoryIndexes(ctx context.Context, repoID uint) ([]domaincodebase.RepositoryIndex, error)
	UpdateRepositoryIndexStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, indexErr string) error
	UpdateRepositoryIndexWikiStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, wikiErr string) error
	UpdateRepositoryIndexSemanticStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, semanticErr string) error
	UpdateRepositoryIndexStats(ctx context.Context, indexID uint, fileCount int, unitCount int, commitHash string) error
	UpdateRepositoryIndexWikiMetadata(ctx context.Context, indexID uint, sourceDigest string, planJSON string, generator string) error
	SetRepositoryIndexCompleted(ctx context.Context, indexID uint, fileCount int, unitCount int, wikiPageCount int) error
	DeleteRepositoryIndexByID(ctx context.Context, indexID uint) error

	// ── 代码单元操作 ──

	// ReplaceCodeUnits 原子地替换指定 indexID 下某个 filePath 的全部代码单元，
	// 并写入对应向量。空 filePath 表示替换整个 index 下的所有单元。
	ReplaceCodeUnits(ctx context.Context, indexID uint, filePath string, units []domaincodebase.CodeUnit, embeddings [][]float32) error

	// SearchCodeUnits 在指定索引中执行向量相似度检索。
	SearchCodeUnits(ctx context.Context, indexID uint, queryEmbedding []float32, topK int) ([]domaincodebase.CodeUnitSearchResult, error)

	// SearchCodeUnitsByType 限定 unitType 后执行检索。
	SearchCodeUnitsByType(ctx context.Context, indexID uint, queryEmbedding []float32, unitType domaincodebase.UnitType, topK int) ([]domaincodebase.CodeUnitSearchResult, error)
	KeywordSearchCodeUnits(ctx context.Context, indexID uint, query string, topK int) ([]domaincodebase.CodeUnitSearchResult, error)

	GetCodeUnitsByFilePath(ctx context.Context, indexID uint, filePath string) ([]domaincodebase.CodeUnit, error)
	DeleteCodeUnitsByFilePath(ctx context.Context, indexID uint, filePath string) error
	DeleteCodeUnitsByIndexID(ctx context.Context, indexID uint) error

	// ── Wiki 页面操作 ──

	ReplaceWikiPages(ctx context.Context, indexID uint, pages []domaincodebase.RepositoryWikiPage, embeddings [][]float32) error
	ListWikiPages(ctx context.Context, indexID uint) ([]domaincodebase.RepositoryWikiPage, error)
	GetWikiPage(ctx context.Context, indexID uint, pageKey string) (*domaincodebase.RepositoryWikiPage, error)
	SearchWikiPages(ctx context.Context, indexID uint, queryEmbedding []float32, topK int) ([]domaincodebase.RepositoryWikiPageSearchResult, error)
	KeywordSearchWikiPages(ctx context.Context, indexID uint, query string, topK int) ([]domaincodebase.RepositoryWikiPageSearchResult, error)
	DeleteWikiPagesByIndexID(ctx context.Context, indexID uint) error
}
