package codebase

import (
	"context"
	"errors"
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

type fakeGitClient struct {
	refs *RemoteRefs
	err  error
}

func (f fakeGitClient) Clone(context.Context, string, string, string) (*CloneResult, error) {
	return nil, errors.New("not implemented")
}

func (f fakeGitClient) Fetch(context.Context, string, string) error {
	return errors.New("not implemented")
}

func (f fakeGitClient) LsRemote(context.Context, string, string) (*RemoteRefs, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.refs, nil
}

func (f fakeGitClient) ResolveRefCommit(context.Context, string, string) (string, error) {
	return "", errors.New("not implemented")
}

func (f fakeGitClient) EnsureDetachedWorktree(context.Context, string, string, string, string, string) (string, error) {
	return "", errors.New("not implemented")
}

func (f fakeGitClient) RemoveWorktrees(string) error {
	return nil
}

func TestPreflightRepositorySuccess(t *testing.T) {
	service := newPreflightTestService(fakeGitClient{
		refs: &RemoteRefs{DefaultBranch: "main", Branches: []string{"main", "dev"}},
	})
	got, err := service.PreflightRepository(context.Background(), PreflightInput{
		RemoteURL:       "git@example.com:org/repo.git",
		DefaultBranch:   "main",
		AllowedBranches: []string{"dev"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if !got.Success || got.Status != "success" || got.DefaultBranch != "main" {
		t.Fatalf("unexpected success result: %#v", got)
	}
}

func TestPreflightRepositoryReportsRemoteFailure(t *testing.T) {
	service := newPreflightTestService(fakeGitClient{err: errors.New("permission denied")})
	got, err := service.PreflightRepository(context.Background(), PreflightInput{RemoteURL: "git@example.com:org/repo.git"})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if got.Success || got.ErrorCode != "git_remote_unreachable" || got.ErrorMessage == "" {
		t.Fatalf("unexpected failure result: %#v", got)
	}
}

func TestPreflightRepositoryRejectsMissingDefaultBranch(t *testing.T) {
	service := newPreflightTestService(fakeGitClient{
		refs: &RemoteRefs{DefaultBranch: "main", Branches: []string{"main"}},
	})
	got, err := service.PreflightRepository(context.Background(), PreflightInput{
		RemoteURL:     "git@example.com:org/repo.git",
		DefaultBranch: "release",
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if got.Success || got.ErrorCode != "default_branch_not_found" {
		t.Fatalf("unexpected missing default result: %#v", got)
	}
}

func TestPreflightRepositoryRejectsMissingAllowedBranch(t *testing.T) {
	service := newPreflightTestService(fakeGitClient{
		refs: &RemoteRefs{DefaultBranch: "main", Branches: []string{"main"}},
	})
	got, err := service.PreflightRepository(context.Background(), PreflightInput{
		RemoteURL:       "git@example.com:org/repo.git",
		AllowedBranches: []string{"dev"},
	})
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	if got.Success || got.ErrorCode != "allowed_branch_not_found" {
		t.Fatalf("unexpected missing allowed result: %#v", got)
	}
}

func newPreflightTestService(git fakeGitClient) *Service {
	service := NewServiceWithRuntime(config.NewRuntime(config.Config{}), nil, nil, nil)
	service.gitClient = git
	return service
}
