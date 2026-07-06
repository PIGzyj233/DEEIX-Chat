package codebase

import (
	"errors"
	"net/http"
	"strconv"

	appcodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/codebase"
	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/response"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/transport/http/middleware"
	"github.com/gin-gonic/gin"
)

// Handler 持有 codebase 模块的 HTTP 处理器。
type Handler struct {
	service *appcodebase.Service
}

// NewHandler 创建 Handler。
func NewHandler(service *appcodebase.Service) *Handler {
	return &Handler{service: service}
}

// Module 包装 Handler，用于路由注册。
type Module struct {
	Handler *Handler
}

// NewModule 创建模块。
func NewModule(handler *Handler) *Module {
	return &Module{Handler: handler}
}

// ─── 请求/响应类型 ────────────────────────────────────────────────────────────

type CreateRepositoryRequest struct {
	Name            string   `json:"name" binding:"required"`
	Description     string   `json:"description"`
	RemoteURL       string   `json:"remote_url" binding:"required"`
	SSHPrivateKey   string   `json:"ssh_private_key"`
	DefaultBranch   string   `json:"default_branch"`
	AllowedBranches []string `json:"allowed_branches"`
}

type PreflightRepositoryRequest struct {
	RemoteURL       string   `json:"remote_url" binding:"required"`
	SSHPrivateKey   string   `json:"ssh_private_key"`
	DefaultBranch   string   `json:"default_branch"`
	AllowedBranches []string `json:"allowed_branches"`
}

type UpdateRepositoryRequest struct {
	Name            *string   `json:"name"`
	Description     *string   `json:"description"`
	DefaultBranch   *string   `json:"default_branch"`
	AllowedBranches *[]string `json:"allowed_branches"`
}

type TriggerIndexRequest struct {
	Branch string `json:"branch"`
}

type SearchRequest struct {
	Query  string `json:"query" binding:"required"`
	Branch string `json:"branch"`
	TopK   int    `json:"top_k"`
}

type RepositoryResponse struct {
	PublicID        string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	RemoteURL       string   `json:"remote_url"`
	DefaultBranch   string   `json:"default_branch"`
	AllowedBranches []string `json:"allowed_branches"`
	SyncStatus      string   `json:"sync_status"`
	SyncPhase       string   `json:"sync_phase,omitempty"`
	SyncMessage     string   `json:"sync_message,omitempty"`
	SyncError       string   `json:"sync_error,omitempty"`
	SyncStartedAt   *string  `json:"sync_started_at,omitempty"`
	LastSyncedAt    *string  `json:"last_synced_at,omitempty"`
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

type PreflightRepositoryResponse struct {
	Success       bool     `json:"success"`
	Status        string   `json:"status"`
	ErrorCode     string   `json:"error_code,omitempty"`
	ErrorMessage  string   `json:"error_message,omitempty"`
	LatencyMS     int64    `json:"latency_ms"`
	DefaultBranch string   `json:"default_branch,omitempty"`
	Branches      []string `json:"branches"`
}

type IndexResponse struct {
	ID               uint    `json:"id"`
	Branch           string  `json:"branch"`
	CommitHash       string  `json:"commit_hash"`
	Status           string  `json:"status"`
	IndexError       string  `json:"error,omitempty"`
	WikiStatus       string  `json:"wiki_status"`
	WikiError        string  `json:"wiki_error,omitempty"`
	SemanticStatus   string  `json:"semantic_status"`
	SemanticError    string  `json:"semantic_error,omitempty"`
	FileCount        int     `json:"file_count"`
	UnitCount        int     `json:"unit_count"`
	WikiPageCount    int     `json:"wiki_page_count"`
	ModelSignature   string  `json:"model_signature,omitempty"`
	WikiSourceDigest string  `json:"wiki_source_digest,omitempty"`
	WikiPlanJSON     string  `json:"wiki_plan_json,omitempty"`
	WikiGenerator    string  `json:"wiki_generator,omitempty"`
	StartedAt        *string `json:"started_at,omitempty"`
	CompletedAt      *string `json:"completed_at,omitempty"`
}

type WikiPageResponse struct {
	PageKey        string  `json:"page_key"`
	ParentKey      string  `json:"parent_key,omitempty"`
	Kind           string  `json:"kind"`
	Title          string  `json:"title"`
	Path           string  `json:"path,omitempty"`
	SortOrder      int     `json:"sort_order"`
	Markdown       string  `json:"markdown,omitempty"`
	ReferencesJSON string  `json:"references_json,omitempty"`
	Score          float32 `json:"score,omitempty"`
	CreatedAt      string  `json:"created_at,omitempty"`
	UpdatedAt      string  `json:"updated_at,omitempty"`
}

type WikiPagesResponse struct {
	Index IndexResponse      `json:"index"`
	Pages []WikiPageResponse `json:"pages"`
}

type CodeUnitResponse struct {
	FilePath   string  `json:"file_path"`
	SymbolName string  `json:"symbol_name,omitempty"`
	UnitType   string  `json:"unit_type"`
	StartLine  int     `json:"start_line"`
	EndLine    int     `json:"end_line"`
	Language   string  `json:"language"`
	Summary    string  `json:"summary"`
	RawContent string  `json:"raw_content,omitempty"`
	Score      float32 `json:"score"`
}

type SearchResponse struct {
	Mode        string             `json:"mode"`
	Results     []CodeUnitResponse `json:"results"`
	WikiResults []WikiPageResponse `json:"wiki_results"`
	CodeResults []CodeUnitResponse `json:"code_results"`
	Status      string             `json:"status"`
	Reason      string             `json:"reason,omitempty"`
}

// ─── 处理器方法 ───────────────────────────────────────────────────────────────

// ListRepositories godoc
// @Summary 代码仓库列表
// @Tags codebase
// @Security BearerAuth
// @Success 200 {array} RepositoryResponse
// @Router /code-repositories [get]
func (h *Handler) ListRepositories(c *gin.Context) {
	userID := middleware.MustUserID(c)
	page, pageSize := pageParams(c)
	items, total, err := h.service.ListRepositories(c.Request.Context(), userID, page, pageSize)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "list repositories failed")
		return
	}
	results := make([]RepositoryResponse, 0, len(items))
	for i := range items {
		results = append(results, toRepositoryResponse(&items[i]))
	}
	response.SuccessPage(c, total, results)
}

// CreateRepository godoc
// @Summary 创建代码仓库
// @Tags codebase
// @Security BearerAuth
// @Param body body CreateRepositoryRequest true "仓库参数"
// @Success 200 {object} RepositoryResponse
// @Router /code-repositories [post]
func (h *Handler) CreateRepository(c *gin.Context) {
	userID := middleware.MustUserID(c)
	var req CreateRepositoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	item, err := h.service.CreateRepository(c.Request.Context(), userID, appcodebase.CreateInput{
		Name:            req.Name,
		Description:     req.Description,
		RemoteURL:       req.RemoteURL,
		SSHPrivateKey:   req.SSHPrivateKey,
		DefaultBranch:   req.DefaultBranch,
		AllowedBranches: req.AllowedBranches,
	})
	if err != nil {
		if errors.Is(err, appcodebase.ErrInvalidInput) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "create repository failed")
		return
	}
	response.Success(c, toRepositoryResponse(item))
}

// PreflightRepository godoc
// @Summary 预检代码仓库远程地址与 SSH 私钥
// @Tags codebase
// @Security BearerAuth
// @Param body body PreflightRepositoryRequest true "预检参数"
// @Success 200 {object} PreflightRepositoryResponse
// @Router /code-repositories/preflight [post]
func (h *Handler) PreflightRepository(c *gin.Context) {
	var req PreflightRepositoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	result, err := h.service.PreflightRepository(c.Request.Context(), appcodebase.PreflightInput{
		RemoteURL:       req.RemoteURL,
		SSHPrivateKey:   req.SSHPrivateKey,
		DefaultBranch:   req.DefaultBranch,
		AllowedBranches: req.AllowedBranches,
	})
	if err != nil {
		if errors.Is(err, appcodebase.ErrInvalidInput) {
			response.Error(c, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(c, http.StatusInternalServerError, "preflight repository failed")
		return
	}
	branches := result.Branches
	if branches == nil {
		branches = []string{}
	}
	response.Success(c, PreflightRepositoryResponse{
		Success:       result.Success,
		Status:        result.Status,
		ErrorCode:     result.ErrorCode,
		ErrorMessage:  result.ErrorMessage,
		LatencyMS:     result.LatencyMS,
		DefaultBranch: result.DefaultBranch,
		Branches:      branches,
	})
}

// UpdateRepository godoc
// @Summary 更新代码仓库元信息
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param body body UpdateRepositoryRequest true "更新参数"
// @Success 200 {object} RepositoryResponse
// @Router /code-repositories/{id} [patch]
func (h *Handler) UpdateRepository(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	var req UpdateRepositoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	item, err := h.service.UpdateRepository(c.Request.Context(), userID, publicID, domaincodebase.CodeRepositoryPatch{
		Name:            req.Name,
		Description:     req.Description,
		DefaultBranch:   req.DefaultBranch,
		AllowedBranches: req.AllowedBranches,
	})
	if err != nil {
		if errors.Is(err, appcodebase.ErrRepoNotFound) {
			response.Error(c, http.StatusNotFound, "repository not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, "update repository failed")
		return
	}
	response.Success(c, toRepositoryResponse(item))
}

// DeleteRepository godoc
// @Summary 删除代码仓库
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Success 200 {object} map[string]bool
// @Router /code-repositories/{id} [delete]
func (h *Handler) DeleteRepository(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	if err := h.service.DeleteRepository(c.Request.Context(), userID, publicID); err != nil {
		if errors.Is(err, appcodebase.ErrRepoNotFound) {
			response.Error(c, http.StatusNotFound, "repository not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, "delete repository failed")
		return
	}
	response.Success(c, map[string]bool{"deleted": true})
}

// SyncRepository godoc
// @Summary 手动触发仓库同步（git fetch）
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Success 200 {object} map[string]bool
// @Router /code-repositories/{id}/sync [post]
func (h *Handler) SyncRepository(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	if err := h.service.SyncRepository(c.Request.Context(), userID, publicID); err != nil {
		switch {
		case errors.Is(err, appcodebase.ErrRepoNotFound):
			response.Error(c, http.StatusNotFound, "repository not found")
		case errors.Is(err, appcodebase.ErrRepoAlreadyBusy):
			response.ErrorWithCode(c, http.StatusConflict, "codebase.repository_syncing", "repository is already syncing")
		default:
			response.Error(c, http.StatusInternalServerError, "sync failed")
		}
		return
	}
	response.Success(c, map[string]bool{"syncing": true})
}

// ListIndexes godoc
// @Summary 查询仓库的全部分支索引
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Success 200 {array} IndexResponse
// @Router /code-repositories/{id}/indexes [get]
func (h *Handler) ListIndexes(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	items, err := h.service.ListIndexes(c.Request.Context(), userID, publicID)
	if err != nil {
		if errors.Is(err, appcodebase.ErrRepoNotFound) {
			response.Error(c, http.StatusNotFound, "repository not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, "list indexes failed")
		return
	}
	results := make([]IndexResponse, 0, len(items))
	for i := range items {
		results = append(results, toIndexResponse(&items[i]))
	}
	response.Success(c, results)
}

// TriggerIndex godoc
// @Summary 触发分支索引构建
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param body body TriggerIndexRequest true "分支参数"
// @Success 200 {object} IndexResponse
// @Router /code-repositories/{id}/indexes [post]
func (h *Handler) TriggerIndex(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	var req TriggerIndexRequest
	_ = c.ShouldBindJSON(&req)
	item, err := h.service.TriggerIndex(c.Request.Context(), userID, publicID, req.Branch)
	if err != nil {
		switch {
		case errors.Is(err, appcodebase.ErrRepoNotFound):
			response.Error(c, http.StatusNotFound, "repository not found")
		case errors.Is(err, appcodebase.ErrBranchNotAllowed):
			response.Error(c, http.StatusForbidden, "branch is not in the allowed list for this repository")
		default:
			response.Error(c, http.StatusInternalServerError, "trigger index failed")
		}
		return
	}
	response.Success(c, toIndexResponse(item))
}

// GetIndex godoc
// @Summary 查询指定分支的索引状态
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param branch path string true "分支名"
// @Success 200 {object} IndexResponse
// @Router /code-repositories/{id}/indexes/{branch} [get]
func (h *Handler) GetIndex(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	branch := c.Param("branch")
	item, err := h.service.GetIndex(c.Request.Context(), userID, publicID, branch)
	if err != nil {
		switch {
		case errors.Is(err, appcodebase.ErrRepoNotFound):
			response.Error(c, http.StatusNotFound, "repository not found")
		case errors.Is(err, appcodebase.ErrIndexNotFound):
			response.Error(c, http.StatusNotFound, "index not found")
		default:
			response.Error(c, http.StatusInternalServerError, "get index failed")
		}
		return
	}
	response.Success(c, toIndexResponse(item))
}

// ListWikiPages godoc
// @Summary 查询代码库 Wiki 页面树
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param branch query string false "分支名"
// @Success 200 {object} WikiPagesResponse
// @Router /code-repositories/{id}/wiki [get]
func (h *Handler) ListWikiPages(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	branch := c.Query("branch")
	pages, index, err := h.service.ListWikiPages(c.Request.Context(), userID, publicID, branch)
	if err != nil {
		switch {
		case errors.Is(err, appcodebase.ErrRepoNotFound):
			response.Error(c, http.StatusNotFound, "repository not found")
		case errors.Is(err, appcodebase.ErrIndexNotFound):
			response.Error(c, http.StatusNotFound, "index not found")
		default:
			response.Error(c, http.StatusInternalServerError, "list wiki pages failed")
		}
		return
	}
	items := make([]WikiPageResponse, 0, len(pages))
	for _, page := range pages {
		items = append(items, toWikiPageResponse(page, 0, false))
	}
	response.Success(c, WikiPagesResponse{Index: toIndexResponse(index), Pages: items})
}

// GetWikiPage godoc
// @Summary 查询代码库 Wiki 页面内容
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param page_key path string true "页面 key"
// @Param branch query string false "分支名"
// @Success 200 {object} WikiPageResponse
// @Router /code-repositories/{id}/wiki/{page_key} [get]
func (h *Handler) GetWikiPage(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	pageKey := c.Param("page_key")
	if len(pageKey) > 0 && pageKey[0] == '/' {
		pageKey = pageKey[1:]
	}
	page, _, err := h.service.GetWikiPage(c.Request.Context(), userID, publicID, c.Query("branch"), pageKey)
	if err != nil {
		switch {
		case errors.Is(err, appcodebase.ErrRepoNotFound):
			response.Error(c, http.StatusNotFound, "repository not found")
		case errors.Is(err, appcodebase.ErrIndexNotFound):
			response.Error(c, http.StatusNotFound, "index not found")
		case errors.Is(err, appcodebase.ErrWikiPageNotFound):
			response.Error(c, http.StatusNotFound, "wiki page not found")
		default:
			response.Error(c, http.StatusInternalServerError, "get wiki page failed")
		}
		return
	}
	response.Success(c, toWikiPageResponse(*page, 0, true))
}

// Search godoc
// @Summary 代码库语义检索
// @Tags codebase
// @Security BearerAuth
// @Param id path string true "仓库 public_id"
// @Param body body SearchRequest true "检索参数"
// @Success 200 {object} SearchResponse
// @Router /code-repositories/{id}/search [post]
func (h *Handler) Search(c *gin.Context) {
	userID := middleware.MustUserID(c)
	publicID := c.Param("id")
	var req SearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.InvalidRequestBody(c, err)
		return
	}
	branch := req.Branch
	codeRepo, err := h.service.GetRepository(c.Request.Context(), userID, publicID)
	if err != nil {
		if errors.Is(err, appcodebase.ErrRepoNotFound) {
			response.Error(c, http.StatusNotFound, "repository not found")
			return
		}
		response.Error(c, http.StatusInternalServerError, "get repository failed")
		return
	}
	if branch == "" {
		branch = codeRepo.DefaultBranch
	}
	index, err := h.service.GetIndex(c.Request.Context(), userID, publicID, branch)
	if err != nil {
		if errors.Is(err, appcodebase.ErrIndexNotFound) {
			response.Error(c, http.StatusNotFound, "index not found for branch "+branch+", please trigger indexing first")
			return
		}
		response.Error(c, http.StatusInternalServerError, "get index failed")
		return
	}
	result, err := h.service.RetrieveForQuery(c.Request.Context(), domaincodebase.RetrieveCodeInput{
		UserID:  userID,
		IndexID: index.ID,
		Query:   req.Query,
		TopK:    req.TopK,
	})
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "search failed")
		return
	}
	units := make([]CodeUnitResponse, 0, len(result.Units))
	for _, u := range result.Units {
		units = append(units, toCodeUnitResponse(u))
	}
	wikiPages := make([]WikiPageResponse, 0, len(result.WikiPages))
	for _, page := range result.WikiPages {
		wikiPages = append(wikiPages, toWikiPageSearchResponse(page))
	}
	response.Success(c, SearchResponse{
		Mode:        result.Mode,
		Results:     units,
		WikiResults: wikiPages,
		CodeResults: units,
		Status:      result.Status,
		Reason:      result.Reason,
	})
}

// ─── 响应映射 ─────────────────────────────────────────────────────────────────

func toRepositoryResponse(item *domaincodebase.CodeRepository) RepositoryResponse {
	allowedBranches := item.AllowedBranches
	if allowedBranches == nil {
		allowedBranches = []string{}
	}
	r := RepositoryResponse{
		PublicID:        item.PublicID,
		Name:            item.Name,
		Description:     item.Description,
		RemoteURL:       item.RemoteURL,
		DefaultBranch:   item.DefaultBranch,
		AllowedBranches: allowedBranches,
		SyncStatus:      item.SyncStatus,
		SyncPhase:       item.SyncPhase,
		SyncMessage:     item.SyncMessage,
		SyncError:       item.SyncError,
		CreatedAt:       item.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:       item.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
	if item.SyncStartedAt != nil {
		s := item.SyncStartedAt.UTC().Format("2006-01-02T15:04:05Z")
		r.SyncStartedAt = &s
	}
	if item.LastSyncedAt != nil {
		s := item.LastSyncedAt.UTC().Format("2006-01-02T15:04:05Z")
		r.LastSyncedAt = &s
	}
	return r
}

func toIndexResponse(item *domaincodebase.RepositoryIndex) IndexResponse {
	r := IndexResponse{
		ID:               item.ID,
		Branch:           item.Branch,
		CommitHash:       item.CommitHash,
		Status:           string(item.IndexStatus),
		IndexError:       item.IndexError,
		WikiStatus:       string(item.WikiStatus),
		WikiError:        item.WikiError,
		SemanticStatus:   string(item.SemanticStatus),
		SemanticError:    item.SemanticError,
		FileCount:        item.FileCount,
		UnitCount:        item.UnitCount,
		WikiPageCount:    item.WikiPageCount,
		ModelSignature:   item.ModelSignature,
		WikiSourceDigest: item.WikiSourceDigest,
		WikiPlanJSON:     item.WikiPlanJSON,
		WikiGenerator:    item.WikiGenerator,
	}
	if item.StartedAt != nil {
		s := item.StartedAt.UTC().Format("2006-01-02T15:04:05Z")
		r.StartedAt = &s
	}
	if item.CompletedAt != nil {
		s := item.CompletedAt.UTC().Format("2006-01-02T15:04:05Z")
		r.CompletedAt = &s
	}
	return r
}

func toWikiPageResponse(page domaincodebase.RepositoryWikiPage, score float32, includeMarkdown bool) WikiPageResponse {
	r := WikiPageResponse{
		PageKey:        page.PageKey,
		ParentKey:      page.ParentKey,
		Kind:           string(page.Kind),
		Title:          page.Title,
		Path:           page.Path,
		SortOrder:      page.SortOrder,
		ReferencesJSON: page.ReferencesJSON,
		Score:          score,
	}
	if includeMarkdown {
		r.Markdown = page.Markdown
	}
	if !page.CreatedAt.IsZero() {
		r.CreatedAt = page.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	if !page.UpdatedAt.IsZero() {
		r.UpdatedAt = page.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	return r
}

func toWikiPageSearchResponse(page domaincodebase.RepositoryWikiPageSearchResult) WikiPageResponse {
	return toWikiPageResponse(page.RepositoryWikiPage, page.Similarity, true)
}

func toCodeUnitResponse(u domaincodebase.CodeUnitSearchResult) CodeUnitResponse {
	return CodeUnitResponse{
		FilePath:   u.FilePath,
		SymbolName: u.SymbolName,
		UnitType:   string(u.UnitType),
		StartLine:  u.StartLine,
		EndLine:    u.EndLine,
		Language:   u.Language,
		Summary:    u.Summary,
		RawContent: u.RawContent,
		Score:      u.Similarity,
	}
}

// pageParams 解析分页查询参数，缺省 page=1、page_size=25，上限 1000。
func pageParams(c *gin.Context) (int, int) {
	page := 1
	pageSize := 25
	const maxPageSize = 1000
	if raw := c.Query("page"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			page = parsed
		}
	}
	if raw := c.Query("page_size"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			if parsed > maxPageSize {
				parsed = maxPageSize
			}
			pageSize = parsed
		}
	}
	return page, pageSize
}
