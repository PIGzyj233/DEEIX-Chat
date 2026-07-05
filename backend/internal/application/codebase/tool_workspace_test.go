package codebase

import (
	"path/filepath"
	"testing"
)

func TestBuildToolTargetKeyRoundTrip(t *testing.T) {
	key := buildToolTargetKey("DEEIX Chat", "abc123456789", "release/v1")
	repoID, branch, err := parseToolTargetKey(key)
	if err != nil {
		t.Fatalf("parse target key: %v", err)
	}
	if repoID != "abc123456789" {
		t.Fatalf("expected repo id abc123456789, got %q", repoID)
	}
	if branch != "release/v1" {
		t.Fatalf("expected branch release/v1, got %q", branch)
	}
}

func TestResolveWorkspacePathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if _, _, err := resolveWorkspacePath(root, "../outside.txt"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
}

func TestResolveWorkspacePathNormalizesRelativeFile(t *testing.T) {
	root := t.TempDir()
	fullPath, relativePath, err := resolveWorkspacePath(root, "backend/../README.md")
	if err != nil {
		t.Fatalf("resolve workspace path: %v", err)
	}
	if relativePath != "README.md" {
		t.Fatalf("expected relative path README.md, got %q", relativePath)
	}
	if fullPath != filepath.Join(root, "README.md") {
		t.Fatalf("expected joined path %q, got %q", filepath.Join(root, "README.md"), fullPath)
	}
}
