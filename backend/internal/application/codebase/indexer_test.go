package codebase

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
	"go.uber.org/zap"
)

func TestIndexBranchBuildsWikiWhenEmbeddingIsNotConfigured(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	tmp := t.TempDir()
	remoteRepo := filepath.Join(tmp, "remote")
	initGitRepo(t, remoteRepo)
	writeFile(t, filepath.Join(remoteRepo, "README.md"), "root content\n")
	runGitTestCommand(t, remoteRepo, "add", "README.md")
	runGitTestCommand(t, remoteRepo, "commit", "-m", "add root file")

	gitClient := NewGitClient(filepath.Join(tmp, "clones"))
	clone, err := gitClient.Clone(context.Background(), remoteRepo, "repo", "")
	if err != nil {
		t.Fatalf("clone repository: %v", err)
	}

	repo := &recordingCodebaseRepository{}
	indexer := NewIndexerWithWikiSummarizer(repo, nil, gitClient, staticWikiSummarizer{}, zap.NewNop())
	result, err := indexer.IndexBranch(context.Background(), config.Config{}, &domaincodebase.CodeRepository{
		ID:        1,
		Name:      "repo",
		LocalPath: clone.LocalPath,
	}, &domaincodebase.RepositoryIndex{
		ID:     2,
		RepoID: 1,
		Branch: "main",
	})
	if err != nil {
		t.Fatalf("index branch: %v", err)
	}
	if result.FileCount != 1 || result.UnitCount == 0 {
		t.Fatalf("unexpected result: %#v", result)
	}
	if len(repo.wikiPages) != 1 || repo.wikiPages[0].PageKey != "overview" {
		t.Fatalf("expected overview wiki page, got %#v", repo.wikiPages)
	}
	if !repo.completed {
		t.Fatal("expected index to be marked complete")
	}
	if got := repo.semanticStatuses[len(repo.semanticStatuses)-1]; got != domaincodebase.IndexStatusUnavailable {
		t.Fatalf("expected semantic unavailable, got %#v", repo.semanticStatuses)
	}
}

func TestIndexBranchPreservesOldWikiWhenLLMIsNotConfigured(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	tmp := t.TempDir()
	remoteRepo := filepath.Join(tmp, "remote")
	initGitRepo(t, remoteRepo)
	writeFile(t, filepath.Join(remoteRepo, "README.md"), "root content\n")
	runGitTestCommand(t, remoteRepo, "add", "README.md")
	runGitTestCommand(t, remoteRepo, "commit", "-m", "add root file")

	gitClient := NewGitClient(filepath.Join(tmp, "clones"))
	clone, err := gitClient.Clone(context.Background(), remoteRepo, "repo", "")
	if err != nil {
		t.Fatalf("clone repository: %v", err)
	}

	repo := &recordingCodebaseRepository{}
	indexer := NewIndexer(repo, nil, gitClient, zap.NewNop())
	_, err = indexer.IndexBranch(context.Background(), config.Config{}, &domaincodebase.CodeRepository{
		ID:        1,
		LocalPath: clone.LocalPath,
	}, &domaincodebase.RepositoryIndex{
		ID:     2,
		RepoID: 1,
		Branch: "main",
	})
	if err == nil || !strings.Contains(err.Error(), "wiki llm route not configured") {
		t.Fatalf("expected wiki llm configuration error, got %v", err)
	}
	if repo.deletedCodeUnits {
		t.Fatal("expected old code units to be preserved when wiki generation fails")
	}
	if len(repo.wikiPages) > 0 {
		t.Fatalf("expected old wiki pages to be preserved, got replacements %#v", repo.wikiPages)
	}
	if repo.completed {
		t.Fatal("expected index not to be marked complete")
	}
	for _, status := range repo.wikiStatuses {
		if status == domaincodebase.IndexStatusReady {
			t.Fatalf("expected wiki not ready, got %#v", repo.wikiStatuses)
		}
	}
}

type staticWikiSummarizer struct{}

func (staticWikiSummarizer) GenerateWiki(_ context.Context, input WikiBuildInput) (*WikiBuildResult, error) {
	return &WikiBuildResult{Pages: []domaincodebase.RepositoryWikiPage{{
		IndexID:    input.Index.ID,
		RepoID:     input.Repository.ID,
		PageKey:    "overview",
		Kind:       domaincodebase.WikiPageKindOverview,
		Title:      "Overview",
		Markdown:   "# Overview\n\nGenerated wiki.",
		TokenCount: 10,
	}}, SourceDigest: "digest", PlanJSON: "{}", Generator: wikiGeneratorVersion}, nil
}

type recordingCodebaseRepository struct {
	statuses         []domaincodebase.IndexStatus
	wikiStatuses     []domaincodebase.IndexStatus
	semanticStatuses []domaincodebase.IndexStatus
	wikiPages        []domaincodebase.RepositoryWikiPage
	deletedCodeUnits bool
	completed        bool
}

func (r *recordingCodebaseRepository) CreateCodeRepository(context.Context, *domaincodebase.CodeRepository) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) ListCodeRepositories(context.Context, uint, int, int) ([]domaincodebase.CodeRepository, int64, error) {
	return nil, 0, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) GetCodeRepositoryByPublicID(context.Context, uint, string) (*domaincodebase.CodeRepository, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) UpdateCodeRepositoryByPublicID(context.Context, uint, string, domaincodebase.CodeRepositoryPatch) (*domaincodebase.CodeRepository, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) BeginCodeRepositorySync(context.Context, uint, string, string) (bool, error) {
	return false, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) UpdateCodeRepositorySyncState(context.Context, uint, string, string, string, string, bool) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) DeleteCodeRepositoryByPublicID(context.Context, uint, string) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) CreateRepositoryIndex(context.Context, *domaincodebase.RepositoryIndex) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) UpsertRepositoryIndex(context.Context, *domaincodebase.RepositoryIndex) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) GetRepositoryIndex(context.Context, uint, string) (*domaincodebase.RepositoryIndex, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) GetRepositoryIndexByID(context.Context, uint) (*domaincodebase.RepositoryIndex, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) ListRepositoryIndexes(context.Context, uint) ([]domaincodebase.RepositoryIndex, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) UpdateRepositoryIndexStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, indexErr string) error {
	r.statuses = append(r.statuses, status)
	return nil
}

func (r *recordingCodebaseRepository) UpdateRepositoryIndexWikiStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, wikiErr string) error {
	r.wikiStatuses = append(r.wikiStatuses, status)
	return nil
}

func (r *recordingCodebaseRepository) UpdateRepositoryIndexSemanticStatus(ctx context.Context, indexID uint, status domaincodebase.IndexStatus, semanticErr string) error {
	r.semanticStatuses = append(r.semanticStatuses, status)
	return nil
}

func (r *recordingCodebaseRepository) UpdateRepositoryIndexStats(context.Context, uint, int, int, string) error {
	return nil
}

func (r *recordingCodebaseRepository) UpdateRepositoryIndexWikiMetadata(context.Context, uint, string, string, string) error {
	return nil
}

func (r *recordingCodebaseRepository) SetRepositoryIndexCompleted(context.Context, uint, int, int, int) error {
	r.completed = true
	return nil
}

func (r *recordingCodebaseRepository) DeleteRepositoryIndexByID(context.Context, uint) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) ReplaceCodeUnits(context.Context, uint, string, []domaincodebase.CodeUnit, [][]float32) error {
	return nil
}

func (r *recordingCodebaseRepository) SearchCodeUnits(context.Context, uint, []float32, int) ([]domaincodebase.CodeUnitSearchResult, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) SearchCodeUnitsByType(context.Context, uint, []float32, domaincodebase.UnitType, int) ([]domaincodebase.CodeUnitSearchResult, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) KeywordSearchCodeUnits(context.Context, uint, string, int) ([]domaincodebase.CodeUnitSearchResult, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) GetCodeUnitsByFilePath(context.Context, uint, string) ([]domaincodebase.CodeUnit, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) DeleteCodeUnitsByFilePath(context.Context, uint, string) error {
	return errors.New("not implemented")
}

func (r *recordingCodebaseRepository) DeleteCodeUnitsByIndexID(context.Context, uint) error {
	r.deletedCodeUnits = true
	return nil
}

func (r *recordingCodebaseRepository) ReplaceWikiPages(ctx context.Context, indexID uint, pages []domaincodebase.RepositoryWikiPage, embeddings [][]float32) error {
	r.wikiPages = append([]domaincodebase.RepositoryWikiPage(nil), pages...)
	return nil
}

func (r *recordingCodebaseRepository) ListWikiPages(context.Context, uint) ([]domaincodebase.RepositoryWikiPage, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) GetWikiPage(context.Context, uint, string) (*domaincodebase.RepositoryWikiPage, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) SearchWikiPages(context.Context, uint, []float32, int) ([]domaincodebase.RepositoryWikiPageSearchResult, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) KeywordSearchWikiPages(context.Context, uint, string, int) ([]domaincodebase.RepositoryWikiPageSearchResult, error) {
	return nil, errors.New("not implemented")
}

func (r *recordingCodebaseRepository) DeleteWikiPagesByIndexID(context.Context, uint) error {
	return nil
}

var _ repository.CodebaseRepository = (*recordingCodebaseRepository)(nil)
