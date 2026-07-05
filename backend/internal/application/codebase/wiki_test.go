package codebase

import (
	"strings"
	"testing"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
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

	prompt := buildWikiUserPrompt(input)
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

func wikiTestUnit(filePath, language string) domaincodebase.CodeUnit {
	return domaincodebase.CodeUnit{
		FilePath: filePath,
		Language: language,
		Summary:  "File: " + filePath + "\nDefines: ImportantSymbol",
	}
}
