package codebase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	models "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"gorm.io/gorm"
)

// Repo 实现 repository.CodebaseRepository 接口。
type Repo struct {
	db *gorm.DB
}

// NewRepo 创建代码库仓储实例。
func NewRepo(db *gorm.DB) *Repo {
	return &Repo{db: db}
}

// ─── 仓库 CRUD ────────────────────────────────────────────────────────────────

func (r *Repo) CreateCodeRepository(ctx context.Context, item *domaincodebase.CodeRepository) error {
	entity := toRepoModel(item)
	if err := r.db.WithContext(ctx).Create(&entity).Error; err != nil {
		return translateError(err)
	}
	*item = toRepoDomain(entity)
	return nil
}

func (r *Repo) ListCodeRepositories(ctx context.Context, userID uint, offset, limit int) ([]domaincodebase.CodeRepository, int64, error) {
	query := r.db.WithContext(ctx).
		Model(&models.CodeRepository{}).
		Where("user_id = ?", userID)

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, translateError(err)
	}

	var items []models.CodeRepository
	q := query.Order("id DESC")
	if limit > 0 {
		q = q.Offset(offset).Limit(limit)
	}
	if err := q.Find(&items).Error; err != nil {
		return nil, 0, translateError(err)
	}
	return toRepoDomains(items), total, nil
}

func (r *Repo) GetCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string) (*domaincodebase.CodeRepository, error) {
	var item models.CodeRepository
	if err := r.db.WithContext(ctx).
		Where("user_id = ? AND public_id = ?", userID, strings.TrimSpace(publicID)).
		First(&item).Error; err != nil {
		return nil, translateError(err)
	}
	result := toRepoDomain(item)
	return &result, nil
}

func (r *Repo) UpdateCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string, patch domaincodebase.CodeRepositoryPatch) (*domaincodebase.CodeRepository, error) {
	updates := make(map[string]interface{})
	if patch.Name != nil {
		updates["name"] = *patch.Name
	}
	if patch.Description != nil {
		updates["description"] = *patch.Description
	}
	if patch.DefaultBranch != nil {
		updates["default_branch"] = *patch.DefaultBranch
	}
	if patch.AllowedBranches != nil {
		updates["allowed_branches_json"] = marshalBranches(*patch.AllowedBranches)
	}
	if len(updates) == 0 {
		return r.GetCodeRepositoryByPublicID(ctx, userID, publicID)
	}
	result := r.db.WithContext(ctx).Model(&models.CodeRepository{}).
		Where("user_id = ? AND public_id = ?", userID, strings.TrimSpace(publicID)).
		Updates(updates)
	if result.Error != nil {
		return nil, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return nil, repository.ErrNotFound
	}
	return r.GetCodeRepositoryByPublicID(ctx, userID, publicID)
}

func (r *Repo) BeginCodeRepositorySync(ctx context.Context, repoID uint, phase string, message string) (bool, error) {
	now := time.Now()
	result := r.db.WithContext(ctx).Model(&models.CodeRepository{}).
		Where("id = ? AND sync_status <> ?", repoID, domaincodebase.SyncStatusSyncing).
		Updates(map[string]interface{}{
			"sync_status":     domaincodebase.SyncStatusSyncing,
			"sync_phase":      strings.TrimSpace(phase),
			"sync_message":    strings.TrimSpace(message),
			"sync_error":      "",
			"sync_started_at": now,
		})
	if result.Error != nil {
		return false, translateError(result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (r *Repo) UpdateCodeRepositorySyncState(ctx context.Context, repoID uint, status string, phase string, message string, syncErr string, markSynced bool) error {
	updates := map[string]interface{}{
		"sync_status":  status,
		"sync_phase":   strings.TrimSpace(phase),
		"sync_message": strings.TrimSpace(message),
		"sync_error":   syncErr,
	}
	if markSynced {
		now := time.Now()
		updates["last_synced_at"] = now
	}
	return translateError(r.db.WithContext(ctx).Model(&models.CodeRepository{}).
		Where("id = ?", repoID).
		Updates(updates).Error)
}

func (r *Repo) DeleteCodeRepositoryByPublicID(ctx context.Context, userID uint, publicID string) error {
	result := r.db.WithContext(ctx).
		Where("user_id = ? AND public_id = ?", userID, strings.TrimSpace(publicID)).
		Delete(&models.CodeRepository{})
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return repository.ErrNotFound
	}
	return nil
}

// ─── 索引 CRUD ────────────────────────────────────────────────────────────────

func (r *Repo) CreateRepositoryIndex(ctx context.Context, item *domaincodebase.RepositoryIndex) error {
	entity := toIndexModel(item)
	if err := r.db.WithContext(ctx).Create(&entity).Error; err != nil {
		return translateError(err)
	}
	*item = toIndexDomain(entity)
	return nil
}

func (r *Repo) UpsertRepositoryIndex(ctx context.Context, item *domaincodebase.RepositoryIndex) error {
	existing, err := r.GetRepositoryIndex(ctx, item.RepoID, item.Branch)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	if existing != nil {
		item.ID = existing.ID
		updates := map[string]interface{}{
			"index_status":    string(item.IndexStatus),
			"index_error":     item.IndexError,
			"wiki_status":     string(item.WikiStatus),
			"wiki_error":      item.WikiError,
			"semantic_status": string(item.SemanticStatus),
			"semantic_error":  item.SemanticError,
		}
		if item.CommitHash != "" {
			updates["commit_hash"] = item.CommitHash
		}
		if item.ModelSignature != "" {
			updates["model_signature"] = item.ModelSignature
		}
		if item.WikiSourceDigest != "" {
			updates["wiki_source_digest"] = item.WikiSourceDigest
		}
		if item.WikiPlanJSON != "" {
			updates["wiki_plan_json"] = item.WikiPlanJSON
		}
		if item.WikiGenerator != "" {
			updates["wiki_generator"] = item.WikiGenerator
		}
		if err := translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
			Where("id = ?", existing.ID).
			Updates(updates).Error); err != nil {
			return err
		}
		refreshed, err := r.GetRepositoryIndex(ctx, item.RepoID, item.Branch)
		if err != nil {
			return err
		}
		*item = *refreshed
		return nil
	}
	return r.CreateRepositoryIndex(ctx, item)
}

func (r *Repo) GetRepositoryIndex(ctx context.Context, repoID uint, branch string) (*domaincodebase.RepositoryIndex, error) {
	var item models.RepositoryIndex
	if err := r.db.WithContext(ctx).
		Where("repo_id = ? AND branch = ?", repoID, strings.TrimSpace(branch)).
		First(&item).Error; err != nil {
		return nil, translateError(err)
	}
	result := toIndexDomain(item)
	return &result, nil
}

func (r *Repo) GetRepositoryIndexByID(ctx context.Context, indexID uint) (*domaincodebase.RepositoryIndex, error) {
	var item models.RepositoryIndex
	if err := r.db.WithContext(ctx).Where("id = ?", indexID).First(&item).Error; err != nil {
		return nil, translateError(err)
	}
	result := toIndexDomain(item)
	return &result, nil
}

func (r *Repo) ListRepositoryIndexes(ctx context.Context, repoID uint) ([]domaincodebase.RepositoryIndex, error) {
	var items []models.RepositoryIndex
	if err := r.db.WithContext(ctx).
		Where("repo_id = ?", repoID).
		Order("id DESC").
		Find(&items).Error; err != nil {
		return nil, translateError(err)
	}
	return toIndexDomains(items), nil
}

func (r *Repo) UpdateRepositoryIndexStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, indexErr string) error {
	updates := map[string]interface{}{
		"index_status": string(status),
		"index_error":  indexErr,
	}
	if status == domaincodebase.IndexStatusEmbedding || status == domaincodebase.IndexStatusWalking {
		now := time.Now()
		updates["started_at"] = now
	}
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(updates).Error)
}

func (r *Repo) UpdateRepositoryIndexWikiStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, wikiErr string) error {
	updates := map[string]interface{}{
		"wiki_status": string(status),
		"wiki_error":  wikiErr,
	}
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(updates).Error)
}

func (r *Repo) UpdateRepositoryIndexSemanticStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, semanticErr string) error {
	updates := map[string]interface{}{
		"semantic_status": string(status),
		"semantic_error":  semanticErr,
	}
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(updates).Error)
}

func (r *Repo) UpdateRepositoryIndexStats(ctx context.Context, indexID uint, fileCount int, unitCount int, commitHash string) error {
	updates := map[string]interface{}{
		"file_count": fileCount,
		"unit_count": unitCount,
	}
	if commitHash != "" {
		updates["commit_hash"] = commitHash
	}
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(updates).Error)
}

func (r *Repo) UpdateRepositoryIndexWikiMetadata(ctx context.Context, indexID uint, sourceDigest string, planJSON string, generator string) error {
	updates := map[string]interface{}{
		"wiki_source_digest": strings.TrimSpace(sourceDigest),
		"wiki_plan_json":     strings.TrimSpace(planJSON),
		"wiki_generator":     strings.TrimSpace(generator),
	}
	if updates["wiki_plan_json"] == "" {
		updates["wiki_plan_json"] = "{}"
	}
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(updates).Error)
}

func (r *Repo) SetRepositoryIndexCompleted(ctx context.Context, indexID uint, fileCount int, unitCount int, wikiPageCount int) error {
	now := time.Now()
	return translateError(r.db.WithContext(ctx).Model(&models.RepositoryIndex{}).
		Where("id = ?", indexID).
		Updates(map[string]interface{}{
			"index_status":    string(domaincodebase.IndexStatusReady),
			"index_error":     "",
			"file_count":      fileCount,
			"unit_count":      unitCount,
			"wiki_page_count": wikiPageCount,
			"completed_at":    now,
		}).Error)
}

func (r *Repo) DeleteRepositoryIndexByID(ctx context.Context, indexID uint) error {
	result := r.db.WithContext(ctx).Where("id = ?", indexID).Delete(&models.RepositoryIndex{})
	if result.Error != nil {
		return translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		return repository.ErrNotFound
	}
	return nil
}

// ─── 代码单元操作 ─────────────────────────────────────────────────────────────

func (r *Repo) ReplaceCodeUnits(ctx context.Context, indexID uint, filePath string, units []domaincodebase.CodeUnit, embeddings [][]float32) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 删除旧单元
		q := tx.Where("index_id = ?", indexID)
		if filePath != "" {
			q = q.Where("file_path = ?", filePath)
		}
		if err := q.Delete(&models.CodeUnit{}).Error; err != nil {
			return err
		}
		if len(units) == 0 {
			return nil
		}
		// 批量插入新单元
		entities := make([]models.CodeUnit, len(units))
		for i, u := range units {
			entities[i] = toUnitModel(u)
		}
		if err := tx.CreateInBatches(&entities, 100).Error; err != nil {
			return err
		}
		// 更新向量（pgvector raw SQL）
		if len(embeddings) > 0 && r.db.Dialector.Name() == "postgres" {
			for i, entity := range entities {
				if i >= len(embeddings) || len(embeddings[i]) == 0 {
					continue
				}
				vec := normalizeVector(embeddings[i], 1536)
				if err := tx.Exec(
					"UPDATE code_units SET embedding = ?::vector WHERE id = ?",
					pgVectorLiteral(vec), entity.ID,
				).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *Repo) SearchCodeUnits(ctx context.Context, indexID uint, queryEmbedding []float32, topK int) ([]domaincodebase.CodeUnitSearchResult, error) {
	return r.searchCodeUnits(ctx, indexID, queryEmbedding, "", topK)
}

func (r *Repo) SearchCodeUnitsByType(ctx context.Context, indexID uint, queryEmbedding []float32, unitType domaincodebase.UnitType, topK int) ([]domaincodebase.CodeUnitSearchResult, error) {
	return r.searchCodeUnits(ctx, indexID, queryEmbedding, string(unitType), topK)
}

func (r *Repo) searchCodeUnits(ctx context.Context, indexID uint, queryEmbedding []float32, unitType string, topK int) ([]domaincodebase.CodeUnitSearchResult, error) {
	if topK <= 0 {
		topK = 10
	}
	vec := normalizeVector(queryEmbedding, 1536)

	type row struct {
		models.CodeUnit
		Similarity float32
	}
	var rows []row

	q := r.db.WithContext(ctx).
		Table("code_units").
		Select("code_units.*, (1 - (embedding <=> ?::vector)) AS similarity", pgVectorLiteral(vec)).
		Where("index_id = ? AND embedding IS NOT NULL", indexID)
	if unitType != "" {
		q = q.Where("unit_type = ?", unitType)
	}
	if err := q.Order("similarity DESC").Limit(topK).Find(&rows).Error; err != nil {
		return nil, translateError(err)
	}

	results := make([]domaincodebase.CodeUnitSearchResult, len(rows))
	for i, row := range rows {
		results[i] = domaincodebase.CodeUnitSearchResult{
			CodeUnit:   toUnitDomain(row.CodeUnit),
			Similarity: row.Similarity,
		}
	}
	return results, nil
}

func (r *Repo) KeywordSearchCodeUnits(ctx context.Context, indexID uint, query string, topK int) ([]domaincodebase.CodeUnitSearchResult, error) {
	if topK <= 0 {
		topK = 10
	}
	terms := keywordTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	q := r.db.WithContext(ctx).
		Where("index_id = ?", indexID).
		Order("unit_type ASC, file_path ASC, start_line ASC").
		Limit(topK)
	for _, term := range terms {
		like := "%" + term + "%"
		q = q.Where("(LOWER(file_path) LIKE ? OR LOWER(symbol_name) LIKE ? OR LOWER(summary) LIKE ? OR LOWER(raw_content) LIKE ?)", like, like, like, like)
	}
	var items []models.CodeUnit
	if err := q.Find(&items).Error; err != nil {
		return nil, translateError(err)
	}
	results := make([]domaincodebase.CodeUnitSearchResult, 0, len(items))
	for _, item := range items {
		results = append(results, domaincodebase.CodeUnitSearchResult{
			CodeUnit:   toUnitDomain(item),
			Similarity: 0,
		})
	}
	return results, nil
}

func (r *Repo) GetCodeUnitsByFilePath(ctx context.Context, indexID uint, filePath string) ([]domaincodebase.CodeUnit, error) {
	var items []models.CodeUnit
	if err := r.db.WithContext(ctx).
		Where("index_id = ? AND file_path = ?", indexID, filePath).
		Order("start_line ASC").
		Find(&items).Error; err != nil {
		return nil, translateError(err)
	}
	return toUnitDomains(items), nil
}

func (r *Repo) DeleteCodeUnitsByFilePath(ctx context.Context, indexID uint, filePath string) error {
	return translateError(r.db.WithContext(ctx).
		Where("index_id = ? AND file_path = ?", indexID, filePath).
		Delete(&models.CodeUnit{}).Error)
}

func (r *Repo) DeleteCodeUnitsByIndexID(ctx context.Context, indexID uint) error {
	return translateError(r.db.WithContext(ctx).
		Where("index_id = ?", indexID).
		Delete(&models.CodeUnit{}).Error)
}

// ─── Wiki 页面操作 ───────────────────────────────────────────────────────────

func (r *Repo) ReplaceWikiPages(ctx context.Context, indexID uint, pages []domaincodebase.RepositoryWikiPage, embeddings [][]float32) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("index_id = ?", indexID).Delete(&models.RepositoryWikiPage{}).Error; err != nil {
			return err
		}
		if len(pages) == 0 {
			return nil
		}
		entities := make([]models.RepositoryWikiPage, len(pages))
		for i, page := range pages {
			entities[i] = toWikiPageModel(page)
		}
		if err := tx.CreateInBatches(&entities, 50).Error; err != nil {
			return err
		}
		if len(embeddings) > 0 && r.db.Dialector.Name() == "postgres" {
			for i, entity := range entities {
				if i >= len(embeddings) || len(embeddings[i]) == 0 {
					continue
				}
				vec := normalizeVector(embeddings[i], 1536)
				if err := tx.Exec(
					"UPDATE repository_wiki_pages SET embedding = ?::vector WHERE id = ?",
					pgVectorLiteral(vec), entity.ID,
				).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (r *Repo) ListWikiPages(ctx context.Context, indexID uint) ([]domaincodebase.RepositoryWikiPage, error) {
	var items []models.RepositoryWikiPage
	if err := r.db.WithContext(ctx).
		Where("index_id = ?", indexID).
		Order("sort_order ASC, id ASC").
		Find(&items).Error; err != nil {
		return nil, translateError(err)
	}
	return toWikiPageDomains(items), nil
}

func (r *Repo) GetWikiPage(ctx context.Context, indexID uint, pageKey string) (*domaincodebase.RepositoryWikiPage, error) {
	var item models.RepositoryWikiPage
	if err := r.db.WithContext(ctx).
		Where("index_id = ? AND page_key = ?", indexID, strings.TrimSpace(pageKey)).
		First(&item).Error; err != nil {
		return nil, translateError(err)
	}
	result := toWikiPageDomain(item)
	return &result, nil
}

func (r *Repo) SearchWikiPages(ctx context.Context, indexID uint, queryEmbedding []float32, topK int) ([]domaincodebase.RepositoryWikiPageSearchResult, error) {
	if topK <= 0 {
		topK = 10
	}
	vec := normalizeVector(queryEmbedding, 1536)
	type row struct {
		models.RepositoryWikiPage
		Similarity float32
	}
	var rows []row
	if err := r.db.WithContext(ctx).
		Table("repository_wiki_pages").
		Select("repository_wiki_pages.*, (1 - (embedding <=> ?::vector)) AS similarity", pgVectorLiteral(vec)).
		Where("index_id = ? AND embedding IS NOT NULL", indexID).
		Order("similarity DESC").
		Limit(topK).
		Find(&rows).Error; err != nil {
		return nil, translateError(err)
	}
	results := make([]domaincodebase.RepositoryWikiPageSearchResult, len(rows))
	for i, row := range rows {
		results[i] = domaincodebase.RepositoryWikiPageSearchResult{
			RepositoryWikiPage: toWikiPageDomain(row.RepositoryWikiPage),
			Similarity:         row.Similarity,
		}
	}
	return results, nil
}

func (r *Repo) KeywordSearchWikiPages(ctx context.Context, indexID uint, query string, topK int) ([]domaincodebase.RepositoryWikiPageSearchResult, error) {
	if topK <= 0 {
		topK = 10
	}
	terms := keywordTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	q := r.db.WithContext(ctx).
		Where("index_id = ?", indexID).
		Order("sort_order ASC, id ASC").
		Limit(topK)
	for _, term := range terms {
		like := "%" + term + "%"
		q = q.Where("(LOWER(page_key) LIKE ? OR LOWER(title) LIKE ? OR LOWER(path) LIKE ? OR LOWER(kind) LIKE ? OR LOWER(markdown) LIKE ?)", like, like, like, like, like)
	}
	var items []models.RepositoryWikiPage
	if err := q.Find(&items).Error; err != nil {
		return nil, translateError(err)
	}
	results := make([]domaincodebase.RepositoryWikiPageSearchResult, 0, len(items))
	for _, item := range items {
		results = append(results, domaincodebase.RepositoryWikiPageSearchResult{
			RepositoryWikiPage: toWikiPageDomain(item),
			Similarity:         0,
		})
	}
	return results, nil
}

func (r *Repo) DeleteWikiPagesByIndexID(ctx context.Context, indexID uint) error {
	return translateError(r.db.WithContext(ctx).
		Where("index_id = ?", indexID).
		Delete(&models.RepositoryWikiPage{}).Error)
}

// ─── 辅助函数 ─────────────────────────────────────────────────────────────────

func keywordTerms(query string) []string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(fields) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(fields))
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.Trim(field, " \t\r\n\"'`.,;:!?()[]{}<>")
		if field == "" || seen[field] {
			continue
		}
		seen[field] = true
		result = append(result, field)
		if len(result) >= 6 {
			break
		}
	}
	return result
}

func translateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return repository.ErrNotFound
	}
	msg := err.Error()
	if strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique") || strings.Contains(msg, "UNIQUE") {
		return repository.ErrDuplicate
	}
	return err
}

func normalizeVector(vec []float32, dims int) []float32 {
	if len(vec) == dims {
		return vec
	}
	result := make([]float32, dims)
	copy(result, vec)
	return result
}

// pgVectorLiteral 将 float32 切片格式化为 pgvector 字面量字符串，如 "[0.1,0.2,...]"。
func pgVectorLiteral(vec []float32) string {
	if len(vec) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(formatFloat(v))
	}
	b.WriteByte(']')
	return b.String()
}

func formatFloat(f float32) string {
	return strings.TrimRight(strings.TrimRight(
		strings.Replace(
			strings.Replace(fmt.Sprintf("%.8f", f), ".", ".", 1),
			"+", "", 1,
		), "0"), ".")
}
