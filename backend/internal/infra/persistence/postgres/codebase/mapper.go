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
	return models.RepositoryIndex{
		RepoID:         d.RepoID,
		Branch:         d.Branch,
		CommitHash:     d.CommitHash,
		IndexStatus:    string(d.IndexStatus),
		IndexError:     d.IndexError,
		FileCount:      d.FileCount,
		UnitCount:      d.UnitCount,
		ModelSignature: d.ModelSignature,
		StartedAt:      d.StartedAt,
		CompletedAt:    d.CompletedAt,
	}
}

func toIndexDomain(m models.RepositoryIndex) domaincodebase.RepositoryIndex {
	return domaincodebase.RepositoryIndex{
		ID:             m.ID,
		RepoID:         m.RepoID,
		Branch:         m.Branch,
		CommitHash:     m.CommitHash,
		IndexStatus:    domaincodebase.IndexStatus(m.IndexStatus),
		IndexError:     m.IndexError,
		FileCount:      m.FileCount,
		UnitCount:      m.UnitCount,
		ModelSignature: m.ModelSignature,
		StartedAt:      m.StartedAt,
		CompletedAt:    m.CompletedAt,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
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
