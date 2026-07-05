package codebase

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/embedding"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

var (
	ErrRepoNotFound     = errors.New("code repository not found")
	ErrIndexNotFound    = errors.New("repository index not found")
	ErrInvalidInput     = errors.New("invalid input")
	ErrRepoAlreadyBusy  = errors.New("repository is already syncing")
	ErrBranchNotAllowed = errors.New("branch is not in the allowed list for this repository")
	ErrWikiPageNotFound = errors.New("repository wiki page not found")
)

type gitOperations interface {
	Clone(ctx context.Context, remoteURL, repoPublicID, sshKeyPEM string) (*CloneResult, error)
	Fetch(ctx context.Context, localPath, sshKeyPEM string) error
	LsRemote(ctx context.Context, remoteURL, sshKeyPEM string) (*RemoteRefs, error)
	ResolveRefCommit(ctx context.Context, localPath, ref string) (string, error)
	EnsureDetachedWorktree(ctx context.Context, localPath, repoPublicID, branch, commit, sshKeyPEM string) (string, error)
	RemoveWorktrees(repoPublicID string) error
}

type codebaseRouteResolver interface {
	ResolveDefaultRoute(ctx context.Context, input channel.ResolveRouteInput) (*channel.ResolvedRoute, error)
}

// Service 提供代码库 QA 系统的核心业务能力。
type Service struct {
	cfg           *config.Runtime
	repo          repository.CodebaseRepository
	embedClient   *embedding.Client
	indexer       *Indexer
	gitClient     gitOperations
	routeResolver codebaseRouteResolver
	llmClient     llmGenerator
	log           *zap.Logger
	toolLocks     sync.Map
	toolFetches   sync.Map
}

// CreateInput 定义创建代码仓库的输入。
type CreateInput struct {
	Name            string
	Description     string
	RemoteURL       string
	SSHPrivateKey   string // 原始 PEM 内容，服务层负责加密后存储
	DefaultBranch   string
	AllowedBranches []string // 允许索引的分支列表；空切片表示不限制
}

type PreflightInput struct {
	RemoteURL       string
	SSHPrivateKey   string
	DefaultBranch   string
	AllowedBranches []string
}

type PreflightResult struct {
	Success       bool
	Status        string
	ErrorCode     string
	ErrorMessage  string
	LatencyMS     int64
	DefaultBranch string
	Branches      []string
}

// NewService 创建服务实例。
func NewService(
	cfg config.Config,
	repo repository.CodebaseRepository,
	embedClient *embedding.Client,
	log *zap.Logger,
) *Service {
	return NewServiceWithRuntime(config.NewRuntime(cfg), repo, embedClient, log)
}

// NewServiceWithRuntime 使用运行时配置容器创建服务实例。
func NewServiceWithRuntime(
	runtimeCfg *config.Runtime,
	repo repository.CodebaseRepository,
	embedClient *embedding.Client,
	log *zap.Logger,
) *Service {
	return NewServiceWithRuntimeAndLLM(runtimeCfg, repo, embedClient, nil, nil, log)
}

// NewServiceWithRuntimeAndLLM 使用运行时配置和内部文本路由创建服务实例。
func NewServiceWithRuntimeAndLLM(
	runtimeCfg *config.Runtime,
	repo repository.CodebaseRepository,
	embedClient *embedding.Client,
	routeResolver codebaseRouteResolver,
	llmClient *llm.Client,
	log *zap.Logger,
) *Service {
	if log == nil {
		log = zap.NewNop()
	}
	cfg := runtimeCfg.Snapshot()
	reposDir := cfg.CodebaseReposDir
	if reposDir == "" {
		reposDir = filepath.Join(cfg.StorageRootDir, "repos")
	}
	gitClient := NewGitClient(reposDir)
	var summarizer WikiSummarizer
	if routeResolver != nil && llmClient != nil {
		summarizer = NewLLMWikiSummarizer(routeResolver, llmClient)
	}
	indexer := NewIndexerWithWikiSummarizer(repo, embedClient, gitClient, summarizer, log)
	return &Service{
		cfg:           runtimeCfg,
		repo:          repo,
		embedClient:   embedClient,
		indexer:       indexer,
		gitClient:     gitClient,
		routeResolver: routeResolver,
		llmClient:     llmClient,
		log:           log,
	}
}

// ─── 仓库管理 ─────────────────────────────────────────────────────────────────

// CreateRepository 注册一个新的代码仓库，并触发 git clone。
func (s *Service) CreateRepository(ctx context.Context, userID uint, input CreateInput) (*domaincodebase.CodeRepository, error) {
	if err := validateCreateInput(input); err != nil {
		return nil, err
	}
	cfg := s.cfg.Snapshot()

	// 加密 SSH 私钥
	sshKeyEnc, err := encryptSSHKey(input.SSHPrivateKey, cfg.DataEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("encrypt ssh key: %w", err)
	}

	defaultBranch := strings.TrimSpace(input.DefaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	publicID := normalizePublicID(uuid.NewString())
	reposDir := cfg.CodebaseReposDir
	if reposDir == "" {
		reposDir = filepath.Join(cfg.StorageRootDir, "repos")
	}
	localPath := filepath.Join(reposDir, publicID)

	item := &domaincodebase.CodeRepository{
		UserID:          userID,
		PublicID:        publicID,
		Name:            strings.TrimSpace(input.Name),
		Description:     strings.TrimSpace(input.Description),
		RemoteURL:       strings.TrimSpace(input.RemoteURL),
		LocalPath:       localPath,
		SSHKeyEnc:       sshKeyEnc,
		DefaultBranch:   defaultBranch,
		AllowedBranches: normalizeBranches(input.AllowedBranches),
		SyncStatus:      domaincodebase.SyncStatusSyncing,
		SyncPhase:       domaincodebase.SyncPhaseQueued,
		SyncMessage:     "waiting to clone repository",
		SyncStartedAt:   ptrTime(time.Now()),
	}
	if err = s.repo.CreateCodeRepository(ctx, item); err != nil {
		return nil, err
	}

	// 异步克隆仓库（不阻塞 API 响应）
	go s.asyncClone(item.ID, item.RemoteURL, item.PublicID, item.SSHKeyEnc)
	return item, nil
}

// ListRepositories 分页查询当前用户的代码仓库，返回当前页数据与总数。
func (s *Service) ListRepositories(ctx context.Context, userID uint, page, pageSize int) ([]domaincodebase.CodeRepository, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 25
	}
	offset := (page - 1) * pageSize
	return s.repo.ListCodeRepositories(ctx, userID, offset, pageSize)
}

// GetRepository 查询单个代码仓库。
func (s *Service) GetRepository(ctx context.Context, userID uint, publicID string) (*domaincodebase.CodeRepository, error) {
	item, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, publicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	return item, nil
}

// UpdateRepository 更新仓库元信息。
func (s *Service) UpdateRepository(ctx context.Context, userID uint, publicID string, patch domaincodebase.CodeRepositoryPatch) (*domaincodebase.CodeRepository, error) {
	item, err := s.repo.UpdateCodeRepositoryByPublicID(ctx, userID, publicID, patch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	return item, nil
}

// DeleteRepository 删除仓库及其所有索引和代码单元。
func (s *Service) DeleteRepository(ctx context.Context, userID uint, publicID string) error {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, publicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrRepoNotFound
		}
		return err
	}
	indexes, err := s.repo.ListRepositoryIndexes(ctx, codeRepo.ID)
	if err != nil {
		return err
	}
	for _, idx := range indexes {
		_ = s.repo.DeleteCodeUnitsByIndexID(ctx, idx.ID)
		_ = s.repo.DeleteWikiPagesByIndexID(ctx, idx.ID)
		_ = s.repo.DeleteRepositoryIndexByID(ctx, idx.ID)
	}
	if err := s.repo.DeleteCodeRepositoryByPublicID(ctx, userID, publicID); err != nil {
		return err
	}
	// 数据库记录删除成功后，清理磁盘上的本地克隆目录（尽力而为，失败不影响删除结果）。
	s.removeLocalClone(codeRepo)
	return nil
}

// removeLocalClone 删除仓库在磁盘上的本地克隆目录。为防止误删，仅当 LocalPath 非空
// 且位于 repos 根目录之下时才执行删除。
func (s *Service) removeLocalClone(codeRepo *domaincodebase.CodeRepository) {
	localPath := strings.TrimSpace(codeRepo.LocalPath)
	if s.gitClient != nil {
		if err := s.gitClient.RemoveWorktrees(codeRepo.PublicID); err != nil {
			s.log.Warn("remove repository worktrees failed",
				zap.String("public_id", codeRepo.PublicID),
				zap.Error(err))
		}
	}
	if localPath == "" {
		return
	}
	cfg := s.cfg.Snapshot()
	reposDir := cfg.CodebaseReposDir
	if reposDir == "" {
		reposDir = filepath.Join(cfg.StorageRootDir, "repos")
	}
	rel, err := filepath.Rel(reposDir, localPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		s.log.Warn("skip removing local clone outside repos dir",
			zap.String("public_id", codeRepo.PublicID),
			zap.String("local_path", localPath))
		return
	}
	if err := os.RemoveAll(localPath); err != nil {
		s.log.Warn("remove local clone failed",
			zap.String("public_id", codeRepo.PublicID),
			zap.String("local_path", localPath),
			zap.Error(err))
	}
}

// SyncRepository 手动触发仓库同步（git fetch + 更新默认分支索引）。
func (s *Service) SyncRepository(ctx context.Context, userID uint, publicID string) error {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, publicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return ErrRepoNotFound
		}
		return err
	}
	if codeRepo.SyncStatus == domaincodebase.SyncStatusSyncing {
		return ErrRepoAlreadyBusy
	}
	started, err := s.repo.BeginCodeRepositorySync(ctx, codeRepo.ID, domaincodebase.SyncPhaseQueued, "waiting to fetch repository")
	if err != nil {
		return err
	}
	if !started {
		return ErrRepoAlreadyBusy
	}
	go s.asyncSync(codeRepo)
	return nil
}

func (s *Service) PreflightRepository(ctx context.Context, input PreflightInput) (*PreflightResult, error) {
	remoteURL := strings.TrimSpace(input.RemoteURL)
	if remoteURL == "" {
		return nil, fmt.Errorf("%w: remote_url is required", ErrInvalidInput)
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	refs, err := s.gitClient.LsRemote(ctx, remoteURL, strings.TrimSpace(input.SSHPrivateKey))
	result := &PreflightResult{
		LatencyMS: time.Since(start).Milliseconds(),
	}
	if err != nil {
		result.Success = false
		result.Status = "failed"
		result.ErrorCode = "git_remote_unreachable"
		result.ErrorMessage = sanitizeGitError(err)
		return result, nil
	}
	result.DefaultBranch = refs.DefaultBranch
	result.Branches = refs.Branches
	branchSet := make(map[string]bool, len(refs.Branches))
	for _, branch := range refs.Branches {
		branchSet[branch] = true
	}
	requestedDefault := strings.TrimSpace(input.DefaultBranch)
	if requestedDefault != "" && !branchSet[requestedDefault] {
		result.Success = false
		result.Status = "failed"
		result.ErrorCode = "default_branch_not_found"
		result.ErrorMessage = "default branch was not found on the remote repository"
		return result, nil
	}
	for _, branch := range normalizeBranches(input.AllowedBranches) {
		if !branchSet[branch] {
			result.Success = false
			result.Status = "failed"
			result.ErrorCode = "allowed_branch_not_found"
			result.ErrorMessage = "one or more allowed branches were not found on the remote repository"
			return result, nil
		}
	}
	result.Success = true
	result.Status = "success"
	return result, nil
}

// ─── 索引管理 ─────────────────────────────────────────────────────────────────

// TriggerIndex 触发指定分支的索引（如不存在则创建，如已存在则重建）。
func (s *Service) TriggerIndex(ctx context.Context, userID uint, repoPublicID, branch string) (*domaincodebase.RepositoryIndex, error) {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, repoPublicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = codeRepo.DefaultBranch
	}

	// 校验分支是否在允许列表中（空列表表示不限制）
	if len(codeRepo.AllowedBranches) > 0 && !isBranchAllowed(branch, codeRepo.AllowedBranches) {
		return nil, ErrBranchNotAllowed
	}

	now := time.Now()
	index := &domaincodebase.RepositoryIndex{
		RepoID:         codeRepo.ID,
		Branch:         branch,
		IndexStatus:    domaincodebase.IndexStatusPending,
		WikiStatus:     domaincodebase.IndexStatusPending,
		SemanticStatus: domaincodebase.IndexStatusPending,
		StartedAt:      &now,
	}
	if err = s.repo.UpsertRepositoryIndex(ctx, index); err != nil {
		return nil, err
	}

	go s.asyncIndex(codeRepo, index)
	return index, nil
}

func (s *Service) ListWikiPages(ctx context.Context, userID uint, repoPublicID string, branch string) ([]domaincodebase.RepositoryWikiPage, *domaincodebase.RepositoryIndex, error) {
	index, err := s.resolveIndex(ctx, userID, repoPublicID, branch)
	if err != nil {
		return nil, nil, err
	}
	pages, err := s.repo.ListWikiPages(ctx, index.ID)
	if err != nil {
		return nil, nil, err
	}
	return pages, index, nil
}

func (s *Service) GetWikiPage(ctx context.Context, userID uint, repoPublicID string, branch string, pageKey string) (*domaincodebase.RepositoryWikiPage, *domaincodebase.RepositoryIndex, error) {
	index, err := s.resolveIndex(ctx, userID, repoPublicID, branch)
	if err != nil {
		return nil, nil, err
	}
	page, err := s.repo.GetWikiPage(ctx, index.ID, pageKey)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, ErrWikiPageNotFound
		}
		return nil, nil, err
	}
	return page, index, nil
}

func (s *Service) resolveIndex(ctx context.Context, userID uint, repoPublicID string, branch string) (*domaincodebase.RepositoryIndex, error) {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, repoPublicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = codeRepo.DefaultBranch
	}
	idx, err := s.repo.GetRepositoryIndex(ctx, codeRepo.ID, branch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrIndexNotFound
		}
		return nil, err
	}
	return idx, nil
}

// ListIndexes 查询仓库的全部分支索引。
func (s *Service) ListIndexes(ctx context.Context, userID uint, repoPublicID string) ([]domaincodebase.RepositoryIndex, error) {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, repoPublicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	return s.repo.ListRepositoryIndexes(ctx, codeRepo.ID)
}

// GetIndex 查询指定分支的索引状态。
func (s *Service) GetIndex(ctx context.Context, userID uint, repoPublicID, branch string) (*domaincodebase.RepositoryIndex, error) {
	codeRepo, err := s.repo.GetCodeRepositoryByPublicID(ctx, userID, repoPublicID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrRepoNotFound
		}
		return nil, err
	}
	idx, err := s.repo.GetRepositoryIndex(ctx, codeRepo.ID, branch)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, ErrIndexNotFound
		}
		return nil, err
	}
	return idx, nil
}

// ─── 代码 RAG 检索 ────────────────────────────────────────────────────────────

// RetrieveForQuery 对代码库执行两阶段 RAG 检索：
//  1. 先检索 file_summary 单元，定位相关文件
//  2. 再在命中文件内检索精确符号单元
func (s *Service) RetrieveForQuery(ctx context.Context, input domaincodebase.RetrieveCodeInput) (domaincodebase.RetrieveCodeResult, error) {
	cfg := s.cfg.Snapshot()
	if strings.TrimSpace(input.Query) == "" {
		return domaincodebase.RetrieveCodeResult{Status: "empty", Reason: "empty_query"}, nil
	}
	topK := input.TopK
	if topK <= 0 {
		topK = 8
	}
	reason := ""
	if !cfg.EmbeddingEnabled || cfg.EmbeddingHost == "" || cfg.RAGModel == "" {
		reason = "embedding_not_configured"
	} else if index, idxErr := s.repo.GetRepositoryIndexByID(ctx, input.IndexID); idxErr == nil && index.SemanticStatus != "" && index.SemanticStatus != domaincodebase.IndexStatusReady {
		switch index.SemanticStatus {
		case domaincodebase.IndexStatusUnavailable:
			reason = "embedding_not_configured"
		case domaincodebase.IndexStatusFailed:
			reason = "semantic_failed"
		default:
			reason = "semantic_not_ready"
		}
	}
	if reason != "" {
		return s.keywordRetrieve(ctx, input, topK, reason)
	}

	// 向量化查询
	embeddings, err := s.indexer.embedTexts(ctx, cfg, []string{input.Query})
	if err != nil || len(embeddings) == 0 {
		return domaincodebase.RetrieveCodeResult{Status: "error", Reason: "embedding_failed"}, err
	}
	queryVec := embeddings[0]

	wikiResults, wikiErr := s.repo.SearchWikiPages(ctx, input.IndexID, queryVec, topK)
	if wikiErr != nil {
		return domaincodebase.RetrieveCodeResult{Status: "error", Reason: "search_failed", Mode: "semantic"}, wikiErr
	}

	// 阶段一：file_summary 检索
	summaryResults, err := s.repo.SearchCodeUnitsByType(ctx, input.IndexID, queryVec, domaincodebase.UnitTypeFileSummary, topK)
	if err != nil {
		return domaincodebase.RetrieveCodeResult{Status: "error", Reason: "search_failed"}, err
	}

	// 阶段二：在命中文件内检索符号
	hitFilePaths := make(map[string]bool, len(summaryResults))
	for _, r := range summaryResults {
		if r.Similarity >= 0.35 {
			hitFilePaths[r.FilePath] = true
		}
	}
	var finalResults []domaincodebase.CodeUnitSearchResult
	finalResults = append(finalResults, summaryResults...)

	if len(hitFilePaths) > 0 {
		symbolResults, err := s.repo.SearchCodeUnits(ctx, input.IndexID, queryVec, topK*3)
		if err == nil {
			for _, r := range symbolResults {
				if r.UnitType != domaincodebase.UnitTypeFileSummary && hitFilePaths[r.FilePath] {
					finalResults = append(finalResults, r)
				}
			}
		}
	}

	if len(finalResults) == 0 {
		if len(wikiResults) == 0 {
			return domaincodebase.RetrieveCodeResult{Status: "empty", Reason: "no_candidates", Mode: "semantic"}, nil
		}
	}
	// 去重（同一 ID 只保留一次）
	seen := make(map[uint]bool, len(finalResults))
	deduped := finalResults[:0]
	for _, r := range finalResults {
		if !seen[r.ID] {
			seen[r.ID] = true
			deduped = append(deduped, r)
		}
	}
	return domaincodebase.RetrieveCodeResult{
		Mode:      "semantic",
		WikiPages: wikiResults,
		Units:     deduped,
		Status:    "hit",
		Reason:    "matched",
	}, nil
}

func (s *Service) keywordRetrieve(ctx context.Context, input domaincodebase.RetrieveCodeInput, topK int, reason string) (domaincodebase.RetrieveCodeResult, error) {
	wikiResults, wikiErr := s.repo.KeywordSearchWikiPages(ctx, input.IndexID, input.Query, topK)
	if wikiErr != nil {
		return domaincodebase.RetrieveCodeResult{Status: "error", Reason: "keyword_search_failed", Mode: "keyword"}, wikiErr
	}
	codeResults, codeErr := s.repo.KeywordSearchCodeUnits(ctx, input.IndexID, input.Query, topK)
	if codeErr != nil {
		return domaincodebase.RetrieveCodeResult{Status: "error", Reason: "keyword_search_failed", Mode: "keyword"}, codeErr
	}
	status := "degraded"
	if len(wikiResults) == 0 && len(codeResults) == 0 {
		status = "empty"
	}
	return domaincodebase.RetrieveCodeResult{
		Mode:      "keyword",
		WikiPages: wikiResults,
		Units:     codeResults,
		Status:    status,
		Reason:    reason,
	}, nil
}

// ─── 后台任务 ─────────────────────────────────────────────────────────────────

func (s *Service) asyncClone(repoID uint, remoteURL, publicID, sshKeyEnc string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cfg := s.cfg.Snapshot()
	sshKeyPEM, err := decryptSSHKey(sshKeyEnc, cfg.DataEncryptionKey)
	if err != nil {
		s.log.Error("decrypt ssh key for clone", zap.Error(err))
		_ = s.repo.UpdateCodeRepositorySyncState(ctx, repoID, domaincodebase.SyncStatusError, domaincodebase.SyncPhaseFailed, "repository clone failed", "decrypt ssh key failed", false)
		return
	}
	_ = s.repo.UpdateCodeRepositorySyncState(ctx, repoID, domaincodebase.SyncStatusSyncing, domaincodebase.SyncPhaseCloning, "cloning repository", "", false)
	_, err = s.gitClient.Clone(ctx, remoteURL, publicID, sshKeyPEM)
	if err != nil {
		s.log.Warn("async clone failed", zap.Uint("repo_id", repoID), zap.Error(err))
		_ = s.repo.UpdateCodeRepositorySyncState(ctx, repoID, domaincodebase.SyncStatusError, domaincodebase.SyncPhaseFailed, "repository clone failed", sanitizeGitError(err), false)
		return
	}
	_ = s.repo.UpdateCodeRepositorySyncState(ctx, repoID, domaincodebase.SyncStatusIdle, domaincodebase.SyncPhaseComplete, "repository clone completed", "", true)
}

func (s *Service) asyncSync(codeRepo *domaincodebase.CodeRepository) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cfg := s.cfg.Snapshot()
	sshKeyPEM, _ := decryptSSHKey(codeRepo.SSHKeyEnc, cfg.DataEncryptionKey)
	_ = s.repo.UpdateCodeRepositorySyncState(ctx, codeRepo.ID, domaincodebase.SyncStatusSyncing, domaincodebase.SyncPhaseFetching, "fetching remote changes", "", false)
	if err := s.gitClient.Fetch(ctx, codeRepo.LocalPath, sshKeyPEM); err != nil {
		_ = s.repo.UpdateCodeRepositorySyncState(ctx, codeRepo.ID, domaincodebase.SyncStatusError, domaincodebase.SyncPhaseFailed, "repository fetch failed", sanitizeGitError(err), false)
		return
	}
	_ = s.repo.UpdateCodeRepositorySyncState(ctx, codeRepo.ID, domaincodebase.SyncStatusIdle, domaincodebase.SyncPhaseComplete, "repository fetch completed", "", true)
}

func (s *Service) asyncIndex(codeRepo *domaincodebase.CodeRepository, index *domaincodebase.RepositoryIndex) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	cfg := s.cfg.Snapshot()
	result, err := s.indexer.IndexBranch(ctx, cfg, codeRepo, index)
	if err != nil {
		s.log.Error("async index failed",
			zap.Uint("repo_id", codeRepo.ID),
			zap.String("branch", index.Branch),
			zap.Error(err),
		)
		_ = s.repo.UpdateRepositoryIndexStatus(ctx, index.ID, domaincodebase.IndexStatusFailed, err.Error())
		_ = s.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusFailed, err.Error())
		return
	}
	s.log.Info("index completed",
		zap.Uint("repo_id", codeRepo.ID),
		zap.String("branch", index.Branch),
		zap.Int("files", result.FileCount),
		zap.Int("units", result.UnitCount),
	)
}

// ─── 校验辅助 ─────────────────────────────────────────────────────────────────

func validateCreateInput(input CreateInput) error {
	if strings.TrimSpace(input.Name) == "" {
		return fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if strings.TrimSpace(input.RemoteURL) == "" {
		return fmt.Errorf("%w: remote_url is required", ErrInvalidInput)
	}
	return nil
}

// isBranchAllowed 检查分支名是否在允许列表中（精确匹配）。
func isBranchAllowed(branch string, allowed []string) bool {
	for _, b := range allowed {
		if b == branch {
			return true
		}
	}
	return false
}

// normalizeBranches 去除空字符串并去重。
func normalizeBranches(branches []string) []string {
	seen := make(map[string]bool, len(branches))
	result := make([]string, 0, len(branches))
	for _, b := range branches {
		b = strings.TrimSpace(b)
		if b != "" && !seen[b] {
			seen[b] = true
			result = append(result, b)
		}
	}
	return result
}

func normalizePublicID(raw string) string {
	return strings.ReplaceAll(raw, "-", "")[:32]
}

func ptrTime(v time.Time) *time.Time {
	return &v
}

func sanitizeGitError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	lines := strings.Split(msg, "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "GIT_SSH_COMMAND=") {
			continue
		}
		cleaned = append(cleaned, line)
	}
	if len(cleaned) == 0 {
		return "git command failed"
	}
	msg = strings.Join(cleaned, "\n")
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}
