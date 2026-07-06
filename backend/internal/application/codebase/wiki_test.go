package codebase

import (
	"encoding/json"
	"strings"
	"testing"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

func TestCompactWikiFileSummariesPrioritizesActiveRuntimeCode(t *testing.T) {
	units := []domaincodebase.CodeUnit{
		wikiTestUnit("_removed/quiche/balsa/balsa_frame.cc", "cpp"),
		wikiTestUnit("_removed/quiche/blind_sign_auth/blind_sign_auth.cc", "cpp"),
		wikiTestUnit("_removed/depstool/depstool.go", "go"),
		wikiTestUnit("rquic/session.cc", "cpp"),
		wikiTestUnit("rquic/video_stream_outgoing.cc", "cpp"),
		wikiTestUnit("shim-rquic1/include/rquic1.h", "cpp"),
		wikiTestUnit("CMakeLists.txt", "text"),
	}

	summaries := compactWikiFileSummaries(units, 4)
	joined := strings.Join(summaries, "\n")
	if strings.Contains(joined, "_removed/") {
		t.Fatalf("expected active files to fit before archive files, got:\n%s", joined)
	}
	for _, want := range []string{"CMakeLists.txt", "rquic/session.cc", "rquic/video_stream_outgoing.cc", "shim-rquic1/include/rquic1.h"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %s in selected summaries, got:\n%s", want, joined)
		}
	}
}

func TestBuildWikiUserPromptMarksArchiveDirectoriesAsDeprioritized(t *testing.T) {
	input := WikiBuildInput{
		FileSummaries: []domaincodebase.CodeUnit{
			wikiTestUnit("_removed/quiche/balsa/balsa_frame.cc", "cpp"),
			wikiTestUnit("rquic/session.cc", "cpp"),
		},
	}

	prompt := buildWikiUserPrompt(input, createWikiPlan(input, "digest"))
	if !strings.Contains(prompt, "_removed: files=1 status=deprioritized:archive") {
		t.Fatalf("expected archive directory profile, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "_removed/quiche/balsa/balsa_frame.cc [cpp deprioritized=archive]") {
		t.Fatalf("expected archive file to be labeled as deprioritized, got:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Treat active directories as the architecture source of truth") {
		t.Fatalf("expected agent-oriented selection guidance, got:\n%s", prompt)
	}
}

func TestBuildFileSummaryIncludesOperationalSignals(t *testing.T) {
	content := `
void Run() {
  QUICHE_LOG(INFO) << "VideoStream: SendIDR: " << reason;
  PLOT("session_send_rate_0624", "total_kbps", 1);
  constexpr const char* RQUIC_CONFIG_bool_enable_playout_buffer = "enable_playout_buffer";
}
`

	summary := buildFileSummary("rquic/video_stream.cc", "cpp", 6, content)
	for _, want := range []string{
		"Signals:",
		"log: VideoStream: SendIDR:",
		"metric: session_send_rate_0624",
		"config: enable_playout_buffer",
	} {
		if !strings.Contains(summary, want) {
			t.Fatalf("expected %q in summary, got:\n%s", want, summary)
		}
	}
}

func TestWikiPlanSkipsWhenSourceDigestMatchesExistingWiki(t *testing.T) {
	input := WikiBuildInput{
		Config:     configForWikiTest(),
		CommitHash: "abc",
		FileSummaries: []domaincodebase.CodeUnit{
			wikiTestUnit("backend/main.go", "go"),
		},
		ExistingPages: []domaincodebase.RepositoryWikiPage{
			{PageKey: "overview", Kind: domaincodebase.WikiPageKindOverview, Title: "Overview", Markdown: "# Overview"},
		},
	}
	digest := computeWikiSourceDigest(input, "model-a")
	input.PreviousSourceDigest = digest

	plan := createWikiPlan(input, digest)
	if !plan.ShouldSkip || plan.Reason == "" {
		t.Fatalf("expected skip plan, got %#v", plan)
	}
	if len(plan.TargetPages) != 1 || plan.TargetPages[0].Action != "unchanged" {
		t.Fatalf("expected unchanged target page, got %#v", plan.TargetPages)
	}
}

func TestWikiPlanMapsChangedFilesToExistingPageReferences(t *testing.T) {
	refs, _ := json.Marshal([]string{"backend/internal/application/codebase/wiki.go"})
	plan := createWikiPlan(WikiBuildInput{
		CommitHash: "def",
		ChangedFiles: []string{
			"backend/internal/application/codebase/wiki.go",
			"frontend/features/wiki/components/app-wiki.tsx",
		},
		ExistingPages: []domaincodebase.RepositoryWikiPage{
			{PageKey: "overview", Markdown: "# Overview", ReferencesJSON: "[]"},
			{PageKey: "codebase", Markdown: "# Codebase", ReferencesJSON: string(refs)},
		},
	}, "next")

	var matched WikiPlanPage
	for _, page := range plan.TargetPages {
		if page.PageKey == "codebase" {
			matched = page
		}
	}
	if matched.Action != "update" || len(matched.Evidence) != 1 {
		t.Fatalf("expected codebase page to be targeted for update, got %#v", matched)
	}
}

func TestMergeWikiPagesPreservesUnchangedAndAppliesIncrementalChanges(t *testing.T) {
	input := WikiBuildInput{
		Repository: &domaincodebase.CodeRepository{ID: 1},
		Index:      &domaincodebase.RepositoryIndex{ID: 2},
		ExistingPages: []domaincodebase.RepositoryWikiPage{
			{PageKey: "overview", Kind: domaincodebase.WikiPageKindOverview, Title: "Overview", Markdown: "# Old", ReferencesJSON: "[]"},
			{PageKey: "architecture", Kind: domaincodebase.WikiPageKindArchitecture, Title: "Architecture", Markdown: "# Architecture", ReferencesJSON: "[]"},
			{PageKey: "obsolete", Kind: domaincodebase.WikiPageKindModule, Title: "Obsolete", Markdown: "# Obsolete", ReferencesJSON: "[]"},
		},
	}
	pages := mergeWikiPages(input.ExistingPages, wikiLLMResponse{
		UpdatedPages: []wikiLLMPage{{
			PageKey:    "overview",
			Title:      "Overview",
			Kind:       "overview",
			Markdown:   "# New",
			References: []string{"README.md"},
		}},
		NewPages: []wikiLLMPage{{
			PageKey:  "runtime",
			Title:    "Runtime",
			Kind:     "module",
			Markdown: "# Runtime",
		}},
		DeletedPageKeys:   []string{"obsolete"},
		UnchangedPageKeys: []string{"architecture"},
	}, input)

	byKey := map[string]domaincodebase.RepositoryWikiPage{}
	for _, page := range pages {
		byKey[page.PageKey] = page
	}
	if byKey["overview"].Markdown != "# New" {
		t.Fatalf("expected updated overview, got %#v", byKey["overview"])
	}
	if byKey["architecture"].Markdown != "# Architecture" {
		t.Fatalf("expected architecture to be preserved, got %#v", byKey["architecture"])
	}
	if _, ok := byKey["obsolete"]; ok {
		t.Fatalf("expected obsolete page to be deleted, got %#v", pages)
	}
	if byKey["runtime"].Kind != domaincodebase.WikiPageKindModule {
		t.Fatalf("expected new module page, got %#v", byKey["runtime"])
	}
}

func TestParseWikiLLMOutputPreservesExistingWikiOnInvalidUpdateResponse(t *testing.T) {
	input := WikiBuildInput{
		ExistingPages: []domaincodebase.RepositoryWikiPage{
			{PageKey: "overview", Kind: domaincodebase.WikiPageKindOverview, Title: "Overview", Markdown: "# Existing", ReferencesJSON: "[]"},
		},
	}
	pages, err := parseWikiLLMOutput("not json", input)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	if len(pages) != 1 || pages[0].Markdown != "# Existing" {
		t.Fatalf("expected existing page to be preserved, got %#v", pages)
	}
}

func wikiTestUnit(filePath, language string) domaincodebase.CodeUnit {
	return domaincodebase.CodeUnit{
		FilePath: filePath,
		Language: language,
		Summary:  "File: " + filePath + "\nDefines: ImportantSymbol",
	}
}

func configForWikiTest() config.Config {
	return config.Config{EmbeddingModelSignature: "embed-a"}
}
