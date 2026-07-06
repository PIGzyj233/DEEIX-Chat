package codebase

import (
	"encoding/json"
	"time"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	models "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
)

// ─── 辅助：AllowedBranches JSON 编解码 ────────────────────────────────────────

func marshalBranches(branches []string) string {
	if len(branches) == 0 {
		return "[]"
	}
	b, err := json.Marshal(branches)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func unmarshalBranches(raw string) []string {
	if raw == "" || raw == "[]" || raw == "null" {
		return nil
	}
	var result []string
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil
	}
	return result
}

// ─── CodeRepository ───────────────────────────────────────────────────────────

func toRepoModel(d *domaincodebase.CodeRepository) models.CodeRepository {
	return models.CodeRepository{
		UserID:              d.UserID,
		PublicID:            d.PublicID,
		Name:                d.Name,
		Description:         d.Description,
		RemoteURL:           d.RemoteURL,
		LocalPath:           d.LocalPath,
		SSHKeyEnc:           d.SSHKeyEnc,
		DefaultBranch:       d.DefaultBranch,
		AllowedBranchesJSON: marshalBranches(d.AllowedBranches),
		SyncStatus:          d.SyncStatus,
		SyncPhase:           d.SyncPhase,
		SyncMessage:         d.SyncMessage,
		SyncError:           d.SyncError,
		SyncStartedAt:       d.SyncStartedAt,
		LastSyncedAt:        d.LastSyncedAt,
	}
}

func toRepoDomain(m models.CodeRepository) domaincodebase.CodeRepository {
	return domaincodebase.CodeRepository{
		ID:              m.ID,
		UserID:          m.UserID,
		PublicID:        m.PublicID,
		Name:            m.Name,
		Description:     m.Description,
		RemoteURL:       m.RemoteURL,
		LocalPath:       m.LocalPath,
		SSHKeyEnc:       m.SSHKeyEnc,
		DefaultBranch:   m.DefaultBranch,
		AllowedBranches: unmarshalBranches(m.AllowedBranchesJSON),
		SyncStatus:      m.SyncStatus,
		SyncPhase:       m.SyncPhase,
		SyncMessage:     m.SyncMessage,
		SyncError:       m.SyncError,
		SyncStartedAt:   m.SyncStartedAt,
		LastSyncedAt:    m.LastSyncedAt,
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}

func toRepoDomains(ms []models.CodeRepository) []domaincodebase.CodeRepository {
	result := make([]domaincodebase.CodeRepository, len(ms))
	for i, m := range ms {
		result[i] = toRepoDomain(m)
	}
	return result
}

// ─── RepositoryIndex ──────────────────────────────────────────────────────────

func toIndexModel(d *domaincodebase.RepositoryIndex) models.RepositoryIndex {
	wikiStatus := d.WikiStatus
	if wikiStatus == "" {
		wikiStatus = d.IndexStatus
	}
	if wikiStatus == "" {
		wikiStatus = domaincodebase.IndexStatusPending
	}
	semanticStatus := d.SemanticStatus
	if semanticStatus == "" {
		semanticStatus = d.IndexStatus
	}
	if semanticStatus == "" {
		semanticStatus = domaincodebase.IndexStatusPending
	}
	return models.RepositoryIndex{
		RepoID:           d.RepoID,
		Branch:           d.Branch,
		CommitHash:       d.CommitHash,
		IndexStatus:      string(d.IndexStatus),
		IndexError:       d.IndexError,
		WikiStatus:       string(wikiStatus),
		WikiError:        d.WikiError,
		SemanticStatus:   string(semanticStatus),
		SemanticError:    d.SemanticError,
		FileCount:        d.FileCount,
		UnitCount:        d.UnitCount,
		WikiPageCount:    d.WikiPageCount,
		ModelSignature:   d.ModelSignature,
		WikiSourceDigest: d.WikiSourceDigest,
		WikiPlanJSON:     firstNonEmptyString(d.WikiPlanJSON, "{}"),
		WikiGenerator:    d.WikiGenerator,
		StartedAt:        d.StartedAt,
		CompletedAt:      d.CompletedAt,
	}
}

func toIndexDomain(m models.RepositoryIndex) domaincodebase.RepositoryIndex {
	return domaincodebase.RepositoryIndex{
		ID:               m.ID,
		RepoID:           m.RepoID,
		Branch:           m.Branch,
		CommitHash:       m.CommitHash,
		IndexStatus:      domaincodebase.IndexStatus(m.IndexStatus),
		IndexError:       m.IndexError,
		WikiStatus:       normalizeCapabilityStatus(m.WikiStatus, domaincodebase.IndexStatus(m.IndexStatus)),
		WikiError:        m.WikiError,
		SemanticStatus:   normalizeCapabilityStatus(m.SemanticStatus, domaincodebase.IndexStatus(m.IndexStatus)),
		SemanticError:    m.SemanticError,
		FileCount:        m.FileCount,
		UnitCount:        m.UnitCount,
		WikiPageCount:    m.WikiPageCount,
		ModelSignature:   m.ModelSignature,
		WikiSourceDigest: m.WikiSourceDigest,
		WikiPlanJSON:     m.WikiPlanJSON,
		WikiGenerator:    m.WikiGenerator,
		StartedAt:        m.StartedAt,
		CompletedAt:      m.CompletedAt,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func normalizeCapabilityStatus(raw string, fallback domaincodebase.IndexStatus) domaincodebase.IndexStatus {
	if raw != "" {
		return domaincodebase.IndexStatus(raw)
	}
	if fallback != "" {
		return fallback
	}
	return domaincodebase.IndexStatusPending
}

func toIndexDomains(ms []models.RepositoryIndex) []domaincodebase.RepositoryIndex {
	result := make([]domaincodebase.RepositoryIndex, len(ms))
	for i, m := range ms {
		result[i] = toIndexDomain(m)
	}
	return result
}

// ─── CodeUnit ─────────────────────────────────────────────────────────────────

func toUnitModel(d domaincodebase.CodeUnit) models.CodeUnit {
	imports := d.ImportsJSON
	if imports == "" {
		imports = "[]"
	}
	return models.CodeUnit{
		IndexID:     d.IndexID,
		RepoID:      d.RepoID,
		UnitType:    string(d.UnitType),
		FilePath:    d.FilePath,
		SymbolName:  d.SymbolName,
		StartLine:   d.StartLine,
		EndLine:     d.EndLine,
		Language:    d.Language,
		Summary:     d.Summary,
		RawContent:  d.RawContent,
		TokenCount:  d.TokenCount,
		ImportsJSON: imports,
		CreatedAt:   time.Now(),
	}
}

func toUnitDomain(m models.CodeUnit) domaincodebase.CodeUnit {
	return domaincodebase.CodeUnit{
		ID:          m.ID,
		IndexID:     m.IndexID,
		RepoID:      m.RepoID,
		UnitType:    domaincodebase.UnitType(m.UnitType),
		FilePath:    m.FilePath,
		SymbolName:  m.SymbolName,
		StartLine:   m.StartLine,
		EndLine:     m.EndLine,
		Language:    m.Language,
		Summary:     m.Summary,
		RawContent:  m.RawContent,
		TokenCount:  m.TokenCount,
		ImportsJSON: m.ImportsJSON,
		CreatedAt:   m.CreatedAt,
	}
}

func toUnitDomains(ms []models.CodeUnit) []domaincodebase.CodeUnit {
	result := make([]domaincodebase.CodeUnit, len(ms))
	for i, m := range ms {
		result[i] = toUnitDomain(m)
	}
	return result
}

// ─── RepositoryWikiPage ──────────────────────────────────────────────────────

func toWikiPageModel(d domaincodebase.RepositoryWikiPage) models.RepositoryWikiPage {
	refs := d.ReferencesJSON
	if refs == "" {
		refs = "[]"
	}
	return models.RepositoryWikiPage{
		IndexID:        d.IndexID,
		RepoID:         d.RepoID,
		PageKey:        d.PageKey,
		ParentKey:      d.ParentKey,
		Kind:           string(d.Kind),
		Title:          d.Title,
		Path:           d.Path,
		SortOrder:      d.SortOrder,
		Markdown:       d.Markdown,
		ReferencesJSON: refs,
		TokenCount:     d.TokenCount,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
}

func toWikiPageDomain(m models.RepositoryWikiPage) domaincodebase.RepositoryWikiPage {
	return domaincodebase.RepositoryWikiPage{
		ID:             m.ID,
		IndexID:        m.IndexID,
		RepoID:         m.RepoID,
		PageKey:        m.PageKey,
		ParentKey:      m.ParentKey,
		Kind:           domaincodebase.WikiPageKind(m.Kind),
		Title:          m.Title,
		Path:           m.Path,
		SortOrder:      m.SortOrder,
		Markdown:       m.Markdown,
		ReferencesJSON: m.ReferencesJSON,
		TokenCount:     m.TokenCount,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}

func toWikiPageDomains(ms []models.RepositoryWikiPage) []domaincodebase.RepositoryWikiPage {
	result := make([]domaincodebase.RepositoryWikiPage, len(ms))
	for i, m := range ms {
		result[i] = toWikiPageDomain(m)
	}
	return result
}
