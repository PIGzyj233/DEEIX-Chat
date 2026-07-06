//go:build cgo

package codebase

import (
	"context"
	"net/url"
	"testing"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	model "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/persistence/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestBeginCodeRepositorySyncSQLitePersistsProgress(t *testing.T) {
	db := openCodebaseSQLiteTestDB(t)
	repo := NewRepo(db)
	ctx := context.Background()
	item := createCodeRepository(t, repo)

	started, err := repo.BeginCodeRepositorySync(ctx, item.ID, domaincodebase.SyncPhaseQueued, "waiting")
	if err != nil {
		t.Fatalf("begin sync: %v", err)
	}
	if !started {
		t.Fatal("expected sync to start")
	}
	got, err := repo.GetCodeRepositoryByPublicID(ctx, item.UserID, item.PublicID)
	if err != nil {
		t.Fatalf("get repo: %v", err)
	}
	if got.SyncStatus != domaincodebase.SyncStatusSyncing || got.SyncPhase != domaincodebase.SyncPhaseQueued || got.SyncMessage != "waiting" {
		t.Fatalf("unexpected sync state: %#v", got)
	}
	if got.SyncStartedAt == nil {
		t.Fatal("expected sync_started_at")
	}

	started, err = repo.BeginCodeRepositorySync(ctx, item.ID, domaincodebase.SyncPhaseQueued, "again")
	if err != nil {
		t.Fatalf("begin sync again: %v", err)
	}
	if started {
		t.Fatal("expected already syncing repository not to start again")
	}
}

func TestUpdateCodeRepositorySyncStateSQLitePersistsSuccessAndFailure(t *testing.T) {
	db := openCodebaseSQLiteTestDB(t)
	repo := NewRepo(db)
	ctx := context.Background()
	item := createCodeRepository(t, repo)

	if err := repo.UpdateCodeRepositorySyncState(ctx, item.ID, domaincodebase.SyncStatusIdle, domaincodebase.SyncPhaseComplete, "done", "", true); err != nil {
		t.Fatalf("update success state: %v", err)
	}
	got, err := repo.GetCodeRepositoryByPublicID(ctx, item.UserID, item.PublicID)
	if err != nil {
		t.Fatalf("get success state: %v", err)
	}
	if got.SyncStatus != domaincodebase.SyncStatusIdle || got.SyncPhase != domaincodebase.SyncPhaseComplete || got.LastSyncedAt == nil {
		t.Fatalf("unexpected success state: %#v", got)
	}

	if err := repo.UpdateCodeRepositorySyncState(ctx, item.ID, domaincodebase.SyncStatusError, domaincodebase.SyncPhaseFailed, "failed", "permission denied", false); err != nil {
		t.Fatalf("update failure state: %v", err)
	}
	got, err = repo.GetCodeRepositoryByPublicID(ctx, item.UserID, item.PublicID)
	if err != nil {
		t.Fatalf("get failure state: %v", err)
	}
	if got.SyncStatus != domaincodebase.SyncStatusError || got.SyncPhase != domaincodebase.SyncPhaseFailed || got.SyncError != "permission denied" {
		t.Fatalf("unexpected failure state: %#v", got)
	}
}

func TestRepositoryIndexWikiMetadataSQLiteRoundTrip(t *testing.T) {
	db := openCodebaseSQLiteTestDB(t)
	repo := NewRepo(db)
	ctx := context.Background()
	item := createCodeRepository(t, repo)
	index := &domaincodebase.RepositoryIndex{
		RepoID:      item.ID,
		Branch:      "main",
		IndexStatus: domaincodebase.IndexStatusPending,
		WikiStatus:  domaincodebase.IndexStatusPending,
	}
	if err := repo.CreateRepositoryIndex(ctx, index); err != nil {
		t.Fatalf("create index: %v", err)
	}

	if err := repo.UpdateRepositoryIndexWikiMetadata(ctx, index.ID, "abc123", `{"mode":"init"}`, "deeix-openwiki-v1"); err != nil {
		t.Fatalf("update wiki metadata: %v", err)
	}
	got, err := repo.GetRepositoryIndex(ctx, item.ID, "main")
	if err != nil {
		t.Fatalf("get index: %v", err)
	}
	if got.WikiSourceDigest != "abc123" || got.WikiPlanJSON != `{"mode":"init"}` || got.WikiGenerator != "deeix-openwiki-v1" {
		t.Fatalf("unexpected wiki metadata: %#v", got)
	}
}

func openCodebaseSQLiteTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+url.QueryEscape(t.Name())+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.CodeRepository{}, &model.RepositoryIndex{}, &model.CodeUnit{}, &model.RepositoryWikiPage{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func createCodeRepository(t *testing.T, repo *Repo) *domaincodebase.CodeRepository {
	t.Helper()
	item := &domaincodebase.CodeRepository{
		UserID:        1,
		PublicID:      "repo1234567890123456789012345678",
		Name:          "repo",
		RemoteURL:     "git@example.com:org/repo.git",
		LocalPath:     "/tmp/repo",
		DefaultBranch: "main",
		SyncStatus:    domaincodebase.SyncStatusIdle,
	}
	if err := repo.CreateCodeRepository(context.Background(), item); err != nil {
		t.Fatalf("create repo: %v", err)
	}
	return item
}
