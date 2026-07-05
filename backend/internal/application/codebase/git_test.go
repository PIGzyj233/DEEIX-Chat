package codebase

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLsRemoteOutputParsesDefaultBranchAndBranches(t *testing.T) {
	raw := "ref: refs/heads/main\tHEAD\nabc123\tHEAD\nabc123\trefs/heads/main\ndef456\trefs/heads/dev\n"
	got, err := parseLsRemoteOutput(raw)
	if err != nil {
		t.Fatalf("parse ls-remote: %v", err)
	}
	if got.DefaultBranch != "main" {
		t.Fatalf("expected default branch main, got %q", got.DefaultBranch)
	}
	assertBranches(t, got.Branches, []string{"main", "dev"})
}

func TestParseLsRemoteOutputFallsBackToFirstBranch(t *testing.T) {
	got, err := parseLsRemoteOutput("abc123\trefs/heads/release\n")
	if err != nil {
		t.Fatalf("parse ls-remote: %v", err)
	}
	if got.DefaultBranch != "release" {
		t.Fatalf("expected fallback branch release, got %q", got.DefaultBranch)
	}
	assertBranches(t, got.Branches, []string{"release"})
}

func TestParseLsRemoteOutputRejectsEmptyOutput(t *testing.T) {
	if _, err := parseLsRemoteOutput(""); err == nil {
		t.Fatal("expected empty output to fail")
	}
}

func TestParseLsRemoteOutputRejectsMalformedOnlyOutput(t *testing.T) {
	if _, err := parseLsRemoteOutput("not-a-ref-line\n"); err == nil {
		t.Fatal("expected malformed output without branches to fail")
	}
}

func TestWriteTempSSHKeyNormalizesEscapedNewlines(t *testing.T) {
	keyFile, err := writeTempSSHKey("\"-----BEGIN OPENSSH PRIVATE KEY-----\\nabc\\n-----END OPENSSH PRIVATE KEY-----\"")
	if err != nil {
		t.Fatalf("write temp ssh key: %v", err)
	}
	defer os.Remove(keyFile)

	got, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatalf("read temp ssh key: %v", err)
	}
	want := "-----BEGIN OPENSSH PRIVATE KEY-----\nabc\n-----END OPENSSH PRIVATE KEY-----\n"
	if string(got) != want {
		t.Fatalf("expected normalized key %q, got %q", want, string(got))
	}
}

func TestWriteTempSSHKeyRejectsPublicKey(t *testing.T) {
	_, err := writeTempSSHKey("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIK public@example.com")
	if err == nil {
		t.Fatal("expected public key to be rejected")
	}
	if !strings.Contains(err.Error(), "not a public key") {
		t.Fatalf("expected public key error, got %v", err)
	}
}

func TestCloneChecksOutWorktreeAndInitializesSubmodules(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	tmp := t.TempDir()
	submoduleRepo := filepath.Join(tmp, "submodule")
	initGitRepo(t, submoduleRepo)
	writeFile(t, filepath.Join(submoduleRepo, "sub.txt"), "submodule content\n")
	runGitTestCommand(t, submoduleRepo, "add", "sub.txt")
	runGitTestCommand(t, submoduleRepo, "commit", "-m", "add submodule file")

	remoteRepo := filepath.Join(tmp, "remote")
	initGitRepo(t, remoteRepo)
	writeFile(t, filepath.Join(remoteRepo, "README.md"), "root content\n")
	runGitTestCommand(t, remoteRepo, "add", "README.md")
	runGitTestCommand(t, remoteRepo, "commit", "-m", "add root file")
	runGitTestCommand(t, remoteRepo, "submodule", "add", submoduleRepo, "deps/sub")
	runGitTestCommand(t, remoteRepo, "commit", "-m", "add submodule")

	client := NewGitClient(filepath.Join(tmp, "clones"))
	result, err := client.Clone(context.Background(), remoteRepo, "repo", "")
	if err != nil {
		t.Fatalf("clone repository: %v", err)
	}

	assertFileExists(t, filepath.Join(result.LocalPath, "README.md"))
	assertFileExists(t, filepath.Join(result.LocalPath, "deps/sub/sub.txt"))

	if err := os.RemoveAll(filepath.Join(result.LocalPath, "deps/sub")); err != nil {
		t.Fatalf("remove submodule checkout: %v", err)
	}
	if err := client.Checkout(context.Background(), result.LocalPath, "main", ""); err != nil {
		t.Fatalf("checkout repository: %v", err)
	}
	assertFileExists(t, filepath.Join(result.LocalPath, "deps/sub/sub.txt"))
}

func TestEnsureDetachedWorktreeKeepsBranchesIsolated(t *testing.T) {
	requireGit(t)
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")

	tmp := t.TempDir()
	remoteRepo := filepath.Join(tmp, "remote")
	initGitRepo(t, remoteRepo)
	writeFile(t, filepath.Join(remoteRepo, "README.md"), "main branch\n")
	runGitTestCommand(t, remoteRepo, "add", "README.md")
	runGitTestCommand(t, remoteRepo, "commit", "-m", "add main readme")

	runGitTestCommand(t, remoteRepo, "checkout", "-b", "dev")
	writeFile(t, filepath.Join(remoteRepo, "README.md"), "dev branch\n")
	runGitTestCommand(t, remoteRepo, "commit", "-am", "update dev readme")
	runGitTestCommand(t, remoteRepo, "checkout", "main")

	client := NewGitClient(filepath.Join(tmp, "clones"))
	result, err := client.Clone(context.Background(), remoteRepo, "repo", "")
	if err != nil {
		t.Fatalf("clone repository: %v", err)
	}
	if err := client.Fetch(context.Background(), result.LocalPath, ""); err != nil {
		t.Fatalf("fetch repository: %v", err)
	}
	mainCommit, err := client.ResolveRefCommit(context.Background(), result.LocalPath, "origin/main")
	if err != nil {
		t.Fatalf("resolve main commit: %v", err)
	}
	devCommit, err := client.ResolveRefCommit(context.Background(), result.LocalPath, "origin/dev")
	if err != nil {
		t.Fatalf("resolve dev commit: %v", err)
	}

	mainWorktree, err := client.EnsureDetachedWorktree(context.Background(), result.LocalPath, "repo", "main", mainCommit, "")
	if err != nil {
		t.Fatalf("prepare main worktree: %v", err)
	}
	devWorktree, err := client.EnsureDetachedWorktree(context.Background(), result.LocalPath, "repo", "dev", devCommit, "")
	if err != nil {
		t.Fatalf("prepare dev worktree: %v", err)
	}

	mainContent, err := os.ReadFile(filepath.Join(mainWorktree, "README.md"))
	if err != nil {
		t.Fatalf("read main worktree file: %v", err)
	}
	devContent, err := os.ReadFile(filepath.Join(devWorktree, "README.md"))
	if err != nil {
		t.Fatalf("read dev worktree file: %v", err)
	}
	if strings.TrimSpace(string(mainContent)) != "main branch" {
		t.Fatalf("expected main worktree content, got %q", string(mainContent))
	}
	if strings.TrimSpace(string(devContent)) != "dev branch" {
		t.Fatalf("expected dev worktree content, got %q", string(devContent))
	}
}

func assertBranches(t *testing.T, got []string, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("expected branches %#v, got %#v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected branches %#v, got %#v", want, got)
		}
	}
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git executable not found: %v", err)
	}
}

func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create repo dir: %v", err)
	}
	runGitTestCommand(t, dir, "init", "-b", "main")
	runGitTestCommand(t, dir, "config", "user.email", "test@example.com")
	runGitTestCommand(t, dir, "config", "user.name", "Test User")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create parent dir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file %s to exist: %v", path, err)
	}
}

func runGitTestCommand(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_ALLOW_PROTOCOL=file")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}
