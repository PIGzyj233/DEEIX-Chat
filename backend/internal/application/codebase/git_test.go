package codebase

import "testing"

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
