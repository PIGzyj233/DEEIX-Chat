package codebase

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/embedding"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"go.uber.org/zap"
)

// Indexer 负责将代码文件转换为可检索的 CodeUnit 并写入向量索引。
type Indexer struct {
	repo           repository.CodebaseRepository
	embedClient    *embedding.Client
	gitClient      *GitClient
	wikiSummarizer WikiSummarizer
	log            *zap.Logger
}

// NewIndexer 创建索引器。
func NewIndexer(
	repo repository.CodebaseRepository,
	embedClient *embedding.Client,
	gitClient *GitClient,
	log *zap.Logger,
) *Indexer {
	if log == nil {
		log = zap.NewNop()
	}
	return &Indexer{
		repo:        repo,
		embedClient: embedClient,
		gitClient:   gitClient,
		log:         log,
	}
}

func NewIndexerWithWikiSummarizer(
	repo repository.CodebaseRepository,
	embedClient *embedding.Client,
	gitClient *GitClient,
	wikiSummarizer WikiSummarizer,
	log *zap.Logger,
) *Indexer {
	idx := NewIndexer(repo, embedClient, gitClient, log)
	idx.wikiSummarizer = wikiSummarizer
	return idx
}

// IndexResult 包含一次索引运行的结果摘要。
type IndexResult struct {
	FileCount  int
	UnitCount  int
	CommitHash string
}

// IndexBranch 对指定仓库的某个分支执行全量索引。
// 流程：fetch → checkout → walk files → generate Wiki → store Wiki/code units → optional embed
func (idx *Indexer) IndexBranch(
	ctx context.Context,
	cfg config.Config,
	codeRepo *domaincodebase.CodeRepository,
	index *domaincodebase.RepositoryIndex,
) (*IndexResult, error) {
	log := idx.log.With(
		zap.Uint("repo_id", codeRepo.ID),
		zap.String("branch", index.Branch),
	)

	// 1. 解密 SSH 私钥（若有）
	sshKeyPEM, err := decryptSSHKey(codeRepo.SSHKeyEnc, cfg.DataEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt ssh key: %w", err)
	}

	// 2. 确保本地仓库存在并拉取最新内容
	_ = idx.repo.UpdateRepositoryIndexStatus(ctx, index.ID, domaincodebase.IndexStatusWalking, "")
	localPath := codeRepo.LocalPath
	if err = idx.gitClient.Fetch(ctx, localPath, sshKeyPEM); err != nil {
		log.Warn("git fetch failed, proceeding with existing local copy", zap.Error(err))
	}
	if err = idx.gitClient.Checkout(ctx, localPath, index.Branch, sshKeyPEM); err != nil {
		return nil, fmt.Errorf("checkout branch %s: %w", index.Branch, err)
	}
	commitHash, err := idx.gitClient.CurrentCommit(ctx, localPath)
	if err != nil {
		return nil, err
	}
	previousCommitHash := strings.TrimSpace(index.CommitHash)
	changedFiles := []string(nil)
	if previousCommitHash != "" && previousCommitHash != commitHash {
		changedFiles, err = idx.gitClient.ChangedFiles(ctx, localPath, previousCommitHash, commitHash)
		if err != nil {
			log.Warn("list changed files failed, falling back to full wiki evidence", zap.Error(err))
			changedFiles = nil
		}
	}

	// 3. 获取所有需要索引的文件列表
	allFiles, err := idx.gitClient.ChangedFiles(ctx, localPath, "", "")
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}

	indexableFiles := make([]string, 0, len(allFiles))
	for _, relPath := range allFiles {
		if isIndexableFile(relPath) {
			indexableFiles = append(indexableFiles, relPath)
		}
	}

	// 4. 逐文件提取结构信息。此阶段只读工作树，不写库，避免 Wiki 生成失败时破坏旧索引。
	_ = idx.repo.UpdateRepositoryIndexStatus(ctx, index.ID, domaincodebase.IndexStatusSummarizing, "")
	_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusSummarizing, "")
	fileUnits := make(map[string][]domaincodebase.CodeUnit, len(indexableFiles))
	fileSummaries := make([]domaincodebase.CodeUnit, 0, len(indexableFiles))
	var failedFiles int
	var lastFileErr error
	for _, relPath := range indexableFiles {
		units, err := idx.extractFileCodeUnits(codeRepo, index, relPath)
		if err != nil {
			failedFiles++
			lastFileErr = err
			log.Warn("skip file due to error", zap.String("path", relPath), zap.Error(err))
			continue
		}
		if len(units) == 0 {
			continue
		}
		fileUnits[relPath] = units
		fileSummaries = append(fileSummaries, units[0])
	}
	if len(indexableFiles) > 0 && len(fileUnits) == 0 && failedFiles > 0 {
		return nil, fmt.Errorf("index files: all %d indexable files failed: %w", failedFiles, lastFileErr)
	}

	// 5. LLM 生成 Wiki。Wiki 失败时不删除旧 Wiki/CodeUnit。
	if idx.wikiSummarizer == nil {
		return nil, ErrWikiLLMNotConfigured
	}
	existingPages, existingPagesErr := idx.repo.ListWikiPages(ctx, index.ID)
	if existingPagesErr != nil {
		existingPages = nil
	}
	wikiResult, err := idx.wikiSummarizer.GenerateWiki(ctx, WikiBuildInput{
		Config:               cfg,
		Repository:           codeRepo,
		Index:                index,
		CommitHash:           commitHash,
		FileSummaries:        fileSummaries,
		ChangedFiles:         changedFiles,
		ExistingPages:        existingPages,
		PreviousSourceDigest: index.WikiSourceDigest,
	})
	if err != nil {
		_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusFailed, err.Error())
		return nil, fmt.Errorf("generate wiki: %w", err)
	}
	if wikiResult == nil || len(wikiResult.Pages) == 0 {
		_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusFailed, "wiki generator returned no pages")
		return nil, fmt.Errorf("generate wiki: no pages returned")
	}
	if err = idx.repo.UpdateRepositoryIndexWikiMetadata(ctx, index.ID, wikiResult.SourceDigest, wikiResult.PlanJSON, wikiResult.Generator); err != nil {
		log.Warn("failed to update wiki metadata", zap.Error(err))
	}
	pages := wikiResult.Pages
	if wikiResult.Skipped {
		_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusReady, "")
		if err = idx.repo.UpdateRepositoryIndexStats(ctx, index.ID, index.FileCount, index.UnitCount, commitHash); err != nil {
			log.Warn("failed to update skipped index commit", zap.Error(err))
		}
		if err = idx.repo.SetRepositoryIndexCompleted(ctx, index.ID, index.FileCount, index.UnitCount, len(pages)); err != nil {
			return nil, err
		}
		return &IndexResult{
			FileCount:  index.FileCount,
			UnitCount:  index.UnitCount,
			CommitHash: commitHash,
		}, nil
	}
	if err = idx.repo.ReplaceWikiPages(ctx, index.ID, pages, nil); err != nil {
		_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusFailed, err.Error())
		return nil, fmt.Errorf("store wiki: %w", err)
	}
	_ = idx.repo.UpdateRepositoryIndexWikiStatus(ctx, index.ID, domaincodebase.IndexStatusReady, "")

	// 6. Wiki 可用后落库源码单元，无 embedding 时仍支持关键词搜索。
	if err = idx.repo.DeleteCodeUnitsByIndexID(ctx, index.ID); err != nil {
		log.Warn("failed to clear old code units", zap.Error(err))
	}
	indexedFiles, totalUnits := idx.storeCodeUnits(ctx, index.ID, fileUnits, nil)

	semanticReady := false
	if err = validateEmbeddingConfig(cfg); err != nil {
		_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, index.ID, domaincodebase.IndexStatusUnavailable, "embedding_not_configured")
	} else {
		semanticReady = idx.embedAndStoreSemanticIndex(ctx, cfg, index.ID, pages, fileUnits)
	}

	// 7. 标记完成。index_status 作为兼容汇总状态，Wiki ready 即代表索引可浏览。
	if err = idx.repo.SetRepositoryIndexCompleted(ctx, index.ID, indexedFiles, totalUnits, len(pages)); err != nil {
		return nil, err
	}
	if err = idx.repo.UpdateRepositoryIndexStats(ctx, index.ID, indexedFiles, totalUnits, commitHash); err != nil {
		log.Warn("failed to update index stats", zap.Error(err))
	}
	if semanticReady {
		_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, index.ID, domaincodebase.IndexStatusReady, "")
	}

	return &IndexResult{
		FileCount:  indexedFiles,
		UnitCount:  totalUnits,
		CommitHash: commitHash,
	}, nil
}

// IncrementalIndexFiles 对指定文件列表执行增量更新索引。
func (idx *Indexer) IncrementalIndexFiles(
	ctx context.Context,
	cfg config.Config,
	codeRepo *domaincodebase.CodeRepository,
	index *domaincodebase.RepositoryIndex,
	changedFiles []string,
) (int, error) {
	var count int
	for _, relPath := range changedFiles {
		if !isIndexableFile(relPath) {
			continue
		}
		units, err := idx.processFile(ctx, cfg, codeRepo, index, relPath)
		if err != nil {
			idx.log.Warn("incremental index skip", zap.String("path", relPath), zap.Error(err))
			continue
		}
		count += len(units)
	}
	return count, nil
}

// processFile 读取文件，提取符号，embed，并写入仓储。
func (idx *Indexer) processFile(
	ctx context.Context,
	cfg config.Config,
	codeRepo *domaincodebase.CodeRepository,
	index *domaincodebase.RepositoryIndex,
	relPath string,
) ([]domaincodebase.CodeUnit, error) {
	units, err := idx.extractFileCodeUnits(codeRepo, index, relPath)
	if err != nil || len(units) == 0 {
		return units, err
	}
	if err = validateEmbeddingConfig(cfg); err != nil {
		if storeErr := idx.repo.ReplaceCodeUnits(ctx, index.ID, relPath, units, nil); storeErr != nil {
			return nil, fmt.Errorf("store units %s: %w", relPath, storeErr)
		}
		return units, nil
	}
	texts := make([]string, len(units))
	for i, u := range units {
		texts[i] = buildEmbedText(u)
	}
	_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, index.ID, domaincodebase.IndexStatusEmbedding, "")
	embeddings, err := idx.embedTexts(ctx, cfg, texts)
	if err != nil {
		return nil, fmt.Errorf("embed %s: %w", relPath, err)
	}
	if err = idx.repo.ReplaceCodeUnits(ctx, index.ID, relPath, units, embeddings); err != nil {
		return nil, fmt.Errorf("store units %s: %w", relPath, err)
	}
	return units, nil
}

// extractFileCodeUnits 读取文件并构建代码单元，不执行持久化或 embedding。
func (idx *Indexer) extractFileCodeUnits(
	codeRepo *domaincodebase.CodeRepository,
	index *domaincodebase.RepositoryIndex,
	relPath string,
) ([]domaincodebase.CodeUnit, error) {
	rawBytes, err := idx.gitClient.ReadFile(codeRepo.LocalPath, relPath)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(rawBytes) {
		return nil, nil // 跳过二进制文件
	}
	content := string(rawBytes)
	lang := detectLanguage(relPath)
	importsJSON := ExtractImports(content, lang)

	units := idx.buildCodeUnits(content, lang, relPath, importsJSON, index.ID, codeRepo.ID)
	if len(units) == 0 {
		return nil, nil
	}

	return units, nil
}

func (idx *Indexer) storeCodeUnits(ctx context.Context, indexID uint, fileUnits map[string][]domaincodebase.CodeUnit, embeddingsByFile map[string][][]float32) (int, int) {
	var indexedFiles int
	var totalUnits int
	for relPath, units := range fileUnits {
		embeddings := embeddingsByFile[relPath]
		if err := idx.repo.ReplaceCodeUnits(ctx, indexID, relPath, units, embeddings); err != nil {
			idx.log.Warn("store code units failed", zap.String("path", relPath), zap.Error(err))
			continue
		}
		indexedFiles++
		totalUnits += len(units)
	}
	return indexedFiles, totalUnits
}

func (idx *Indexer) embedAndStoreSemanticIndex(ctx context.Context, cfg config.Config, indexID uint, pages []domaincodebase.RepositoryWikiPage, fileUnits map[string][]domaincodebase.CodeUnit) bool {
	_ = idx.repo.UpdateRepositoryIndexStatus(ctx, indexID, domaincodebase.IndexStatusEmbedding, "")
	_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, indexID, domaincodebase.IndexStatusEmbedding, "")

	pageTexts := make([]string, 0, len(pages))
	for _, page := range pages {
		pageTexts = append(pageTexts, wikiPageEmbedText(page))
	}
	pageEmbeddings, err := idx.embedTexts(ctx, cfg, pageTexts)
	if err != nil {
		_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, indexID, domaincodebase.IndexStatusFailed, err.Error())
		idx.log.Warn("embed wiki pages failed", zap.Error(err))
		return false
	}
	if err = idx.repo.ReplaceWikiPages(ctx, indexID, pages, pageEmbeddings); err != nil {
		_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, indexID, domaincodebase.IndexStatusFailed, err.Error())
		idx.log.Warn("store wiki embeddings failed", zap.Error(err))
		return false
	}

	embeddingsByFile := make(map[string][][]float32, len(fileUnits))
	for relPath, units := range fileUnits {
		texts := make([]string, len(units))
		for i, unit := range units {
			texts[i] = buildEmbedText(unit)
		}
		embeddings, embedErr := idx.embedTexts(ctx, cfg, texts)
		if embedErr != nil {
			_ = idx.repo.UpdateRepositoryIndexSemanticStatus(ctx, indexID, domaincodebase.IndexStatusFailed, embedErr.Error())
			idx.log.Warn("embed code units failed", zap.String("path", relPath), zap.Error(embedErr))
			return false
		}
		embeddingsByFile[relPath] = embeddings
	}
	idx.storeCodeUnits(ctx, indexID, fileUnits, embeddingsByFile)
	return true
}

// buildCodeUnits 根据文件内容构建代码单元列表。
// 策略：
//   - 小文件（< 300 行）：整体作为一个 file_summary 单元
//   - 有可识别符号：为每个顶级函数/类建立独立单元
//   - 始终添加一个 file_summary 单元（包含文件路径和整体摘要）
func (idx *Indexer) buildCodeUnits(
	content, lang, relPath, importsJSON string,
	indexID, repoID uint,
) []domaincodebase.CodeUnit {
	lines := strings.Split(content, "\n")
	lineCount := len(lines)

	var units []domaincodebase.CodeUnit

	// file_summary 单元（始终添加）
	summary := buildFileSummary(relPath, lang, lineCount, content)
	fileSummaryUnit := domaincodebase.CodeUnit{
		IndexID:     indexID,
		RepoID:      repoID,
		UnitType:    domaincodebase.UnitTypeFileSummary,
		FilePath:    relPath,
		SymbolName:  "",
		StartLine:   1,
		EndLine:     lineCount,
		Language:    lang,
		Summary:     summary,
		RawContent:  TruncateRawContent(content, 16*1024),
		TokenCount:  estimateTokenCount(summary),
		ImportsJSON: importsJSON,
	}
	units = append(units, fileSummaryUnit)

	// 符号级单元（文件超过 50 行时提取）
	if lineCount > 50 {
		symbols := ExtractSymbols(content, lang)
		for _, sym := range symbols {
			if sym.EndLine < sym.StartLine {
				sym.EndLine = sym.StartLine
			}
			// 提取符号原始代码
			start := sym.StartLine - 1
			end := sym.EndLine
			if end > lineCount {
				end = lineCount
			}
			rawContent := strings.Join(lines[start:end], "\n")
			if len(rawContent) > maxRawContentBytes {
				continue // 跳过超大单个符号
			}
			symSummary := fmt.Sprintf("%s %s in %s", sym.Kind, sym.Name, filepath.Base(relPath))
			unitType := kindToUnitType(sym.Kind)
			units = append(units, domaincodebase.CodeUnit{
				IndexID:     indexID,
				RepoID:      repoID,
				UnitType:    unitType,
				FilePath:    relPath,
				SymbolName:  sym.Name,
				StartLine:   sym.StartLine,
				EndLine:     sym.EndLine,
				Language:    lang,
				Summary:     symSummary,
				RawContent:  rawContent,
				TokenCount:  estimateTokenCount(rawContent),
				ImportsJSON: importsJSON,
			})
		}
	}
	return units
}

func kindToUnitType(kind string) domaincodebase.UnitType {
	switch kind {
	case "class", "interface", "struct", "enum":
		return domaincodebase.UnitTypeClass
	case "function", "method":
		return domaincodebase.UnitTypeFunction
	default:
		return domaincodebase.UnitTypeModule
	}
}

// buildFileSummary 生成文件的文字摘要（不依赖 LLM，基于结构信息）。
func buildFileSummary(relPath, lang string, lineCount int, content string) string {
	base := filepath.Base(relPath)
	dir := filepath.Dir(relPath)
	symbols := ExtractSymbols(content, lang)

	var symbolNames []string
	for _, s := range symbols {
		if len(symbolNames) < 10 {
			symbolNames = append(symbolNames, s.Name)
		}
	}

	var parts []string
	parts = append(parts, fmt.Sprintf("File: %s (%s, %d lines)", relPath, lang, lineCount))
	if dir != "." {
		parts = append(parts, fmt.Sprintf("Package/module: %s", dir))
	}
	if len(symbolNames) > 0 {
		parts = append(parts, fmt.Sprintf("Defines: %s", strings.Join(symbolNames, ", ")))
	}
	// 文件头部注释作为描述（前 10 行中的注释）
	headerComment := extractHeaderComment(content, lang)
	if headerComment != "" {
		parts = append(parts, headerComment)
	}
	if signals := extractOperationalSignals(content); len(signals) > 0 {
		parts = append(parts, "Signals: "+strings.Join(signals, "; "))
	}
	_ = base
	return strings.Join(parts, "\n")
}

func extractOperationalSignals(content string) []string {
	lines := strings.Split(content, "\n")
	seen := map[string]bool{}
	signals := make([]string, 0, 12)
	add := func(kind, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		signal := kind + ": " + value
		if seen[signal] {
			return
		}
		seen[signal] = true
		signals = append(signals, signal)
	}
	for _, line := range lines {
		if len(signals) >= 12 {
			break
		}
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.Contains(trimmed, "PLOT(") {
			if value := firstQuotedValue(trimmed); value != "" {
				add("metric", value)
			}
			continue
		}
		if strings.Contains(trimmed, "QUICHE_LOG") ||
			strings.Contains(trimmed, "RTC_LOG") ||
			strings.Contains(lower, "log.") ||
			strings.Contains(lower, "logger.") {
			if value := firstQuotedValue(trimmed); value != "" {
				add("log", value)
			}
			continue
		}
		if strings.Contains(lower, "config") || strings.Contains(trimmed, "_CONFIG_") {
			if value := firstQuotedValue(trimmed); value != "" {
				add("config", value)
			}
		}
	}
	return signals
}

func firstQuotedValue(line string) string {
	for _, quote := range []byte{'"', '\''} {
		start := strings.IndexByte(line, quote)
		if start < 0 {
			continue
		}
		rest := line[start+1:]
		end := strings.IndexByte(rest, quote)
		if end >= 3 {
			return rest[:end]
		}
	}
	return ""
}

// buildEmbedText 构建用于向量化的文本。
// 对 file_summary 使用摘要文本；对符号级单元使用「摘要 + 代码」组合。
func buildEmbedText(u domaincodebase.CodeUnit) string {
	if u.UnitType == domaincodebase.UnitTypeFileSummary {
		return u.Summary
	}
	// 符号单元：结合摘要和精简的原始代码
	raw := u.RawContent
	if len(raw) > 4096 {
		raw = raw[:4096]
	}
	return u.Summary + "\n\n" + raw
}

// extractHeaderComment 提取文件头部的注释块内容。
func extractHeaderComment(content, lang string) string {
	lines := strings.Split(content, "\n")
	var comments []string
	for i, line := range lines {
		if i >= 15 {
			break
		}
		trimmed := strings.TrimSpace(line)
		switch lang {
		case "go", "typescript", "javascript", "java", "csharp", "rust", "kotlin", "cpp", "c":
			if strings.HasPrefix(trimmed, "//") {
				comments = append(comments, strings.TrimPrefix(strings.TrimPrefix(trimmed, "//"), " "))
			} else if strings.HasPrefix(trimmed, "/*") || strings.HasPrefix(trimmed, "*") {
				text := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(trimmed, "/*"), "*/"), "* ")
				if text != "" {
					comments = append(comments, text)
				}
			}
		case "python", "ruby", "shell", "yaml":
			if strings.HasPrefix(trimmed, "#") {
				comments = append(comments, strings.TrimPrefix(strings.TrimPrefix(trimmed, "#"), " "))
			}
		}
	}
	if len(comments) == 0 {
		return ""
	}
	result := strings.Join(comments, " ")
	if len(result) > 300 {
		result = result[:300]
	}
	return result
}

// estimateTokenCount 粗略估算文本 token 数（2 chars/token）。
func estimateTokenCount(text string) int {
	runes := utf8.RuneCountInString(text)
	if runes <= 0 {
		return 0
	}
	return runes/2 + 1
}

// embedTexts 批量调用 embedding API。
func (idx *Indexer) embedTexts(ctx context.Context, cfg config.Config, texts []string) ([][]float32, error) {
	if err := validateEmbeddingConfig(cfg); err != nil {
		return nil, err
	}
	if idx.embedClient == nil {
		return nil, fmt.Errorf("embedding client not configured")
	}
	batchSize := cfg.EmbedBatchSize
	if batchSize <= 0 {
		batchSize = 20
	}
	var all [][]float32
	for start := 0; start < len(texts); start += batchSize {
		end := start + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch, err := idx.embedClient.CallAPI(
			ctx,
			strings.TrimRight(cfg.EmbeddingHost, "/"),
			cfg.EmbeddingKey,
			cfg.RAGModel,
			texts[start:end],
			cfg.EmbeddingTimeoutSeconds,
		)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
	}
	return all, nil
}

func validateEmbeddingConfig(cfg config.Config) error {
	if !cfg.EmbeddingEnabled || cfg.EmbeddingHost == "" || cfg.RAGModel == "" {
		return fmt.Errorf("embedding not configured")
	}
	return nil
}
