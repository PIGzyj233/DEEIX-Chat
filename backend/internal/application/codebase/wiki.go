package codebase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/llm"
)

var ErrWikiLLMNotConfigured = errors.New("wiki llm route not configured")

const wikiGeneratorVersion = "deeix-openwiki-v1"

type wikiRouteResolver interface {
	ResolveDefaultRoute(ctx context.Context, input channel.ResolveRouteInput) (*channel.ResolvedRoute, error)
}

type routeStatusRecorder interface {
	MarkRouteSuccess(ctx context.Context, route *channel.ResolvedRoute)
	MarkRouteFailure(ctx context.Context, route *channel.ResolvedRoute, cause error)
}

type llmGenerator interface {
	Generate(ctx context.Context, route llm.RouteConfig, input llm.GenerateInput) (*llm.GenerateOutput, error)
}

type WikiSummarizer interface {
	GenerateWiki(ctx context.Context, input WikiBuildInput) (*WikiBuildResult, error)
}

type WikiBuildInput struct {
	Config               config.Config
	Repository           *domaincodebase.CodeRepository
	Index                *domaincodebase.RepositoryIndex
	CommitHash           string
	FileSummaries        []domaincodebase.CodeUnit
	ChangedFiles         []string
	ExistingPages        []domaincodebase.RepositoryWikiPage
	PreviousSourceDigest string
}

type WikiBuildResult struct {
	Pages        []domaincodebase.RepositoryWikiPage
	SourceDigest string
	PlanJSON     string
	Generator    string
	Skipped      bool
}

type WikiPlan struct {
	Mode           string         `json:"mode"`
	ShouldSkip     bool           `json:"should_skip"`
	Reason         string         `json:"reason"`
	SourceDigest   string         `json:"source_digest"`
	Generator      string         `json:"generator"`
	CommitHash     string         `json:"commit_hash"`
	PreviousDigest string         `json:"previous_digest,omitempty"`
	ChangedFiles   []string       `json:"changed_files,omitempty"`
	TargetPages    []WikiPlanPage `json:"target_pages"`
}

type WikiPlanPage struct {
	PageKey  string   `json:"page_key"`
	Action   string   `json:"action"`
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence,omitempty"`
}

type LLMWikiSummarizer struct {
	resolver wikiRouteResolver
	llm      llmGenerator
}

func NewLLMWikiSummarizer(resolver wikiRouteResolver, generator llmGenerator) *LLMWikiSummarizer {
	return &LLMWikiSummarizer{
		resolver: resolver,
		llm:      generator,
	}
}

func (s *LLMWikiSummarizer) GenerateWiki(ctx context.Context, input WikiBuildInput) (*WikiBuildResult, error) {
	if s == nil || s.resolver == nil || s.llm == nil {
		return nil, ErrWikiLLMNotConfigured
	}
	route, err := s.resolver.ResolveDefaultRoute(ctx, channel.ResolveRouteInput{
		TaskType: channel.TaskTypeChat,
		Scope:    channel.RouteScopeInternal,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrWikiLLMNotConfigured, err)
	}
	modelID := strings.TrimSpace(route.UpstreamModel)
	sourceDigest := computeWikiSourceDigest(input, modelID)
	plan := createWikiPlan(input, sourceDigest)
	planJSON := marshalWikiPlan(plan)
	if plan.ShouldSkip {
		return &WikiBuildResult{
			Pages:        normalizeExistingWikiPages(input.ExistingPages, input),
			SourceDigest: sourceDigest,
			PlanJSON:     planJSON,
			Generator:    wikiGeneratorVersion,
			Skipped:      true,
		}, nil
	}

	routeConfig := llm.RouteConfig{
		Protocol:            route.Protocol,
		BaseURL:             route.BaseURL,
		APIKey:              route.APIKey,
		HeadersJSON:         route.HeadersJSON,
		ConnectTimeoutMS:    route.ConnectTimeoutMS,
		ReadTimeoutMS:       route.ReadTimeoutMS,
		StreamIdleTimeoutMS: route.StreamIdleTimeoutMS,
		Endpoint:            llm.DefaultEndpointForAdapter(route.Protocol),
		UpstreamModel:       route.UpstreamModel,
	}
	request := llm.GenerateInput{
		DisableTools: true,
		Messages: []llm.Message{
			{Role: "system", Content: wikiSystemPrompt()},
			{Role: "user", Content: buildWikiUserPrompt(input, plan)},
		},
		Options: map[string]interface{}{
			"temperature":     0.2,
			"response_format": map[string]string{"type": "json_object"},
		},
	}
	output, err := s.llm.Generate(ctx, routeConfig, request)
	if err != nil {
		if recorder, ok := s.resolver.(routeStatusRecorder); ok {
			recorder.MarkRouteFailure(ctx, route, err)
		}
		return nil, err
	}
	if recorder, ok := s.resolver.(routeStatusRecorder); ok {
		recorder.MarkRouteSuccess(ctx, route)
	}
	pages, err := parseWikiLLMOutput(outputText(output), input)
	if err != nil {
		return nil, err
	}
	return &WikiBuildResult{
		Pages:        pages,
		SourceDigest: sourceDigest,
		PlanJSON:     planJSON,
		Generator:    wikiGeneratorVersion,
	}, nil
}

func wikiSystemPrompt() string {
	return strings.TrimSpace(`You generate concise engineering wiki pages for a code repository.
Return JSON only.

For init/full generation, use this schema:
{"pages":[{"page_key":"overview","title":"Overview","kind":"overview|architecture|module|file","parent_key":"","path":"","markdown":"# Title\n...","references":["path/to/file.go"]}]}

For maintenance updates, use this schema:
{"updated_pages":[{"page_key":"overview","title":"Overview","kind":"overview|architecture|module|file","parent_key":"","path":"","markdown":"# Title\n...","references":["path/to/file.go"]}],"new_pages":[],"deleted_page_keys":[],"unchanged_page_keys":["architecture"]}

Rules:
- Write for an LLM coding agent that must read code quickly and diagnose production issues.
- Do not invent files, modules, APIs, business rules, logs, metrics, or behavior.
- Ground every important claim in source paths, existing wiki pages, or changed-file evidence from the prompt.
- Prioritize active runtime/build/API code over archived, generated, vendored, fixture, or removed code.
- If the prompt marks paths as deprioritized, mention that boundary but do not base the architecture on those paths.
- Include an overview page, an architecture page, and module pages for important runtime domains when possible.
- Each important page should answer: what it owns, where to start reading, key data/control flow, and how to debug likely failures.
- Include concrete log names, metric names, config keys, API names, or file paths when present in the input.
- Every implementation claim should cite source paths in plain text.
- Prefer module pages over one page per file unless the repository is tiny.
- Avoid thin pages. Merge tiny topics into a broader overview or module page.
- During maintenance updates, edit only pages directly affected by changed files. Preserve accurate existing pages via unchanged_page_keys.
- Keep pages dense, factual, and useful as a code navigation index.`)
}

func buildWikiUserPrompt(input WikiBuildInput, plan WikiPlan) string {
	var b strings.Builder
	repoName := ""
	description := ""
	branch := ""
	if input.Repository != nil {
		repoName = input.Repository.Name
		description = input.Repository.Description
	}
	if input.Index != nil {
		branch = input.Index.Branch
	}
	fmt.Fprintf(&b, "Repository: %s\n", repoName)
	if strings.TrimSpace(description) != "" {
		fmt.Fprintf(&b, "Description: %s\n", description)
	}
	fmt.Fprintf(&b, "Branch: %s\nCommit: %s\nMode: %s\nGenerator: %s\n\n", branch, input.CommitHash, plan.Mode, wikiGeneratorVersion)
	b.WriteString("Wiki update plan:\n")
	b.WriteString(marshalWikiPlan(plan))
	b.WriteString("\n\n")
	if len(input.ChangedFiles) > 0 {
		b.WriteString("Changed files since previous wiki source digest:\n")
		for _, file := range cleanStringList(input.ChangedFiles, 80) {
			fmt.Fprintf(&b, "- %s\n", file)
		}
		b.WriteString("\n")
	}
	if len(input.ExistingPages) > 0 {
		b.WriteString("Existing wiki pages available for maintenance updates:\n")
		for _, page := range compactExistingWikiPages(input.ExistingPages, 20) {
			fmt.Fprintf(&b, "- %s\n", page)
		}
		b.WriteString("\n")
	}
	profile := buildWikiRepositoryProfile(input.FileSummaries)
	if profile != "" {
		b.WriteString(profile)
		b.WriteString("\n\n")
	}
	b.WriteString("Selected file summaries for wiki generation:\n")
	for _, summary := range compactWikiFileSummaries(input.FileSummaries, 160) {
		b.WriteString("- ")
		b.WriteString(summary)
		b.WriteByte('\n')
	}
	return truncateString(b.String(), 24000)
}

func computeWikiSourceDigest(input WikiBuildInput, modelID string) string {
	hash := sha256.New()
	writeHashPart := func(label string, value string) {
		hash.Write([]byte(label))
		hash.Write([]byte{0})
		hash.Write([]byte(value))
		hash.Write([]byte{0})
	}
	writeHashPart("generator", wikiGeneratorVersion)
	writeHashPart("commit", strings.TrimSpace(input.CommitHash))
	writeHashPart("model", strings.TrimSpace(modelID))
	writeHashPart("embedding_model_signature", strings.TrimSpace(input.Config.EmbeddingModelSignature))
	for _, item := range selectWikiFileSummaries(input.FileSummaries, 512) {
		unit := item.unit
		writeHashPart("file", filepath.ToSlash(strings.TrimSpace(unit.FilePath)))
		writeHashPart("language", strings.TrimSpace(unit.Language))
		writeHashPart("summary", strings.TrimSpace(unit.Summary))
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}

func createWikiPlan(input WikiBuildInput, sourceDigest string) WikiPlan {
	mode := "init"
	if len(input.ExistingPages) > 0 {
		mode = "update"
	}
	plan := WikiPlan{
		Mode:           mode,
		Reason:         "build initial repository wiki",
		SourceDigest:   sourceDigest,
		Generator:      wikiGeneratorVersion,
		CommitHash:     strings.TrimSpace(input.CommitHash),
		PreviousDigest: strings.TrimSpace(input.PreviousSourceDigest),
		ChangedFiles:   cleanStringList(input.ChangedFiles, 200),
	}
	if mode == "update" {
		plan.Reason = "refresh wiki pages affected by repository changes"
	}
	if sourceDigest != "" && sourceDigest == strings.TrimSpace(input.PreviousSourceDigest) && len(input.ExistingPages) > 0 {
		plan.ShouldSkip = true
		plan.Reason = "source digest matches previous wiki generation"
		for _, page := range input.ExistingPages {
			plan.TargetPages = append(plan.TargetPages, WikiPlanPage{
				PageKey: page.PageKey,
				Action:  "unchanged",
				Reason:  "existing page already matches current source digest",
			})
		}
		return plan
	}
	if mode == "init" {
		plan.TargetPages = initialWikiPlanPages(input.FileSummaries)
		return plan
	}
	plan.TargetPages = updateWikiPlanPages(input.ExistingPages, input.ChangedFiles)
	return plan
}

func initialWikiPlanPages(units []domaincodebase.CodeUnit) []WikiPlanPage {
	pages := []WikiPlanPage{
		{PageKey: "overview", Action: "create", Reason: "entrypoint for repository purpose, layout, and change guidance"},
		{PageKey: "architecture", Action: "create", Reason: "summarize runtime architecture and major data/control flows"},
	}
	seenTop := map[string]bool{}
	for _, item := range selectWikiFileSummaries(units, 80) {
		if item.deprioritized {
			continue
		}
		top := item.top
		if top == "." || seenTop[top] {
			continue
		}
		seenTop[top] = true
		pages = append(pages, WikiPlanPage{
			PageKey:  normalizeWikiPageKey(top),
			Action:   "create",
			Reason:   "document active top-level runtime area",
			Evidence: []string{item.unit.FilePath},
		})
		if len(pages) >= 8 {
			break
		}
	}
	return pages
}

func updateWikiPlanPages(existing []domaincodebase.RepositoryWikiPage, changedFiles []string) []WikiPlanPage {
	changedFiles = cleanStringList(changedFiles, 200)
	if len(changedFiles) == 0 {
		return []WikiPlanPage{{PageKey: "overview", Action: "review", Reason: "repository digest changed without path-level evidence"}}
	}
	pages := make([]WikiPlanPage, 0, len(existing))
	matched := map[string][]string{}
	for _, page := range existing {
		for _, changed := range changedFiles {
			if wikiPageReferencesPath(page, changed) {
				matched[page.PageKey] = append(matched[page.PageKey], changed)
			}
		}
	}
	for _, page := range existing {
		evidence := cleanStringList(matched[page.PageKey], 20)
		action := "unchanged"
		reason := "no changed files matched this page"
		if len(evidence) > 0 {
			action = "update"
			reason = "changed files match page source references or path scope"
		}
		pages = append(pages, WikiPlanPage{
			PageKey:  page.PageKey,
			Action:   action,
			Reason:   reason,
			Evidence: evidence,
		})
	}
	if len(pages) == 0 {
		pages = append(pages, WikiPlanPage{PageKey: "overview", Action: "update", Reason: "existing wiki was empty; rebuild entrypoint", Evidence: changedFiles})
	}
	return pages
}

func wikiPageReferencesPath(page domaincodebase.RepositoryWikiPage, changedPath string) bool {
	changedPath = filepath.ToSlash(strings.TrimSpace(changedPath))
	if changedPath == "" {
		return false
	}
	if strings.TrimSpace(page.Path) != "" && pathScopeMatches(page.Path, changedPath) {
		return true
	}
	for _, ref := range parseWikiReferences(page.ReferencesJSON) {
		if pathScopeMatches(ref, changedPath) {
			return true
		}
	}
	return strings.Contains(page.Markdown, changedPath)
}

func pathScopeMatches(scope string, changedPath string) bool {
	scope = strings.Trim(filepath.ToSlash(strings.TrimSpace(scope)), "/")
	changedPath = strings.Trim(filepath.ToSlash(strings.TrimSpace(changedPath)), "/")
	if scope == "" || changedPath == "" {
		return false
	}
	return scope == changedPath || strings.HasPrefix(changedPath, scope+"/") || strings.HasPrefix(scope, changedPath+"/")
}

func parseWikiReferences(raw string) []string {
	var refs []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &refs); err != nil {
		return nil
	}
	return refs
}

func marshalWikiPlan(plan WikiPlan) string {
	raw, err := json.Marshal(plan)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func compactExistingWikiPages(pages []domaincodebase.RepositoryWikiPage, limit int) []string {
	if limit <= 0 || len(pages) == 0 {
		return nil
	}
	result := make([]string, 0, min(limit, len(pages)))
	for _, page := range pages {
		refs := parseWikiReferences(page.ReferencesJSON)
		refText := ""
		if len(refs) > 0 {
			refText = " refs=" + strings.Join(cleanStringList(refs, 6), ",")
		}
		result = append(result, fmt.Sprintf("%s [%s path=%s%s]: %s", page.PageKey, page.Kind, page.Path, refText, truncateString(collapseWikiWhitespace(page.Markdown), 360)))
		if len(result) >= limit {
			break
		}
	}
	return result
}

func collapseWikiWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func compactWikiFileSummaries(units []domaincodebase.CodeUnit, limit int) []string {
	if len(units) == 0 {
		return nil
	}
	items := selectWikiFileSummaries(units, limit)
	result := make([]string, 0, len(items))
	for _, item := range items {
		unit := item.unit
		text := strings.ReplaceAll(unit.Summary, "\n", " ")
		meta := ""
		if item.deprioritized {
			meta = " deprioritized=" + item.reason
		} else if item.reason != "" {
			meta = " signal=" + item.reason
		}
		result = append(result, fmt.Sprintf("%s [%s%s]: %s", unit.FilePath, unit.Language, meta, truncateString(text, 240)))
	}
	return result
}

type wikiFileSummaryItem struct {
	unit          domaincodebase.CodeUnit
	score         int
	top           string
	reason        string
	deprioritized bool
}

func selectWikiFileSummaries(units []domaincodebase.CodeUnit, limit int) []wikiFileSummaryItem {
	if limit <= 0 || len(units) == 0 {
		return nil
	}
	items := make([]wikiFileSummaryItem, 0, len(units))
	for _, unit := range units {
		items = append(items, scoreWikiFileSummary(unit))
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].score != items[j].score {
			return items[i].score > items[j].score
		}
		return items[i].unit.FilePath < items[j].unit.FilePath
	})

	selected := make([]wikiFileSummaryItem, 0, min(limit, len(items)))
	seen := map[string]bool{}
	add := func(item wikiFileSummaryItem) bool {
		if len(selected) >= limit || seen[item.unit.FilePath] {
			return false
		}
		seen[item.unit.FilePath] = true
		selected = append(selected, item)
		return true
	}

	// Keep high-signal root/build/API files even in large repos.
	for _, item := range items {
		if item.deprioritized {
			continue
		}
		if item.reason == "root" || item.reason == "manifest" || item.reason == "build" || item.reason == "api" {
			add(item)
		}
	}

	// Ensure broad active top-level coverage before spending the whole budget on
	// one large subtree.
	const perTopInitial = 8
	byTop := map[string]int{}
	for _, item := range items {
		if item.deprioritized {
			continue
		}
		if byTop[item.top] >= perTopInitial {
			continue
		}
		if add(item) {
			byTop[item.top]++
		}
	}

	// Fill remaining budget with best active files.
	for _, item := range items {
		if item.deprioritized {
			continue
		}
		add(item)
	}

	// Include a small sample of deprioritized paths so the generated wiki can
	// explain archive/vendor boundaries without letting them dominate.
	const deprioritizedSample = 8
	addedDeprioritized := 0
	for _, item := range items {
		if !item.deprioritized {
			continue
		}
		if add(item) {
			addedDeprioritized++
			if addedDeprioritized >= deprioritizedSample {
				break
			}
		}
	}

	sort.SliceStable(selected, func(i, j int) bool {
		if selected[i].deprioritized != selected[j].deprioritized {
			return !selected[i].deprioritized
		}
		if selected[i].top != selected[j].top {
			return selected[i].top < selected[j].top
		}
		if selected[i].score != selected[j].score {
			return selected[i].score > selected[j].score
		}
		return selected[i].unit.FilePath < selected[j].unit.FilePath
	})
	return selected
}

func scoreWikiFileSummary(unit domaincodebase.CodeUnit) wikiFileSummaryItem {
	filePath := filepath.ToSlash(strings.TrimSpace(unit.FilePath))
	lower := strings.ToLower(filePath)
	top := wikiTopPath(filePath)
	deprioritized, reason := wikiDeprioritizedPathReason(lower)
	score := 0
	if deprioritized {
		score -= 200
	} else {
		score += 40
	}

	base := strings.ToLower(path.Base(lower))
	switch {
	case base == "readme.md" || base == "agents.md" || base == "contributing.md":
		score += 70
		reason = firstNonEmpty(reason, "root")
	case base == "cmakelists.txt" || base == "makefile" || strings.HasPrefix(base, "docker-compose"):
		score += 65
		reason = firstNonEmpty(reason, "build")
	case isManifestFile(base):
		score += 60
		reason = firstNonEmpty(reason, "manifest")
	}
	if strings.Contains(lower, "/include/") || strings.Contains(lower, "/api/") ||
		strings.Contains(lower, "/transport/http/") || strings.Contains(lower, "/cmd/") {
		score += 35
		reason = firstNonEmpty(reason, "api")
	}
	if strings.Contains(unit.Summary, "Defines:") {
		score += 15
	}
	if isTestLikePath(lower) {
		score -= 35
		reason = firstNonEmpty(reason, "test")
	}
	if strings.Contains(lower, "/examples/") || strings.HasPrefix(lower, "examples/") {
		score -= 25
		reason = firstNonEmpty(reason, "example")
	}
	if unit.Language == "markdown" && base != "readme.md" && base != "agents.md" {
		score -= 15
	}
	return wikiFileSummaryItem{
		unit:          unit,
		score:         score,
		top:           top,
		reason:        reason,
		deprioritized: deprioritized,
	}
}

func buildWikiRepositoryProfile(units []domaincodebase.CodeUnit) string {
	if len(units) == 0 {
		return ""
	}
	type dirStats struct {
		total         int
		active        int
		deprioritized int
		reason        string
	}
	stats := map[string]*dirStats{}
	for _, unit := range units {
		filePath := filepath.ToSlash(strings.TrimSpace(unit.FilePath))
		top := wikiTopPath(filePath)
		deprioritized, reason := wikiDeprioritizedPathReason(strings.ToLower(filePath))
		item := stats[top]
		if item == nil {
			item = &dirStats{}
			stats[top] = item
		}
		item.total++
		if deprioritized {
			item.deprioritized++
			item.reason = firstNonEmpty(item.reason, reason)
		} else {
			item.active++
		}
	}

	type row struct {
		top string
		*dirStats
	}
	rows := make([]row, 0, len(stats))
	for top, stat := range stats {
		rows = append(rows, row{top: top, dirStats: stat})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].active != rows[j].active {
			return rows[i].active > rows[j].active
		}
		if rows[i].total != rows[j].total {
			return rows[i].total > rows[j].total
		}
		return rows[i].top < rows[j].top
	})

	var b strings.Builder
	b.WriteString("Repository structure profile for agent-oriented wiki generation:\n")
	b.WriteString("- Treat active directories as the architecture source of truth. Treat deprioritized directories as boundaries or historical/vendor context unless the user asks about them.\n")
	b.WriteString("- Top-level file distribution:\n")
	for i, item := range rows {
		if i >= 24 {
			break
		}
		status := "active"
		if item.active == 0 && item.deprioritized > 0 {
			status = "deprioritized:" + item.reason
		} else if item.deprioritized > 0 {
			status = fmt.Sprintf("mixed active=%d deprioritized=%d", item.active, item.deprioritized)
		}
		fmt.Fprintf(&b, "  - %s: files=%d status=%s\n", item.top, item.total, status)
	}
	return strings.TrimSpace(b.String())
}

func wikiTopPath(filePath string) string {
	filePath = strings.Trim(filepath.ToSlash(filePath), "/")
	if filePath == "" {
		return "."
	}
	parts := strings.Split(filePath, "/")
	if len(parts) == 1 {
		return "."
	}
	return parts[0]
}

func wikiDeprioritizedPathReason(lowerPath string) (bool, string) {
	parts := strings.Split(filepath.ToSlash(lowerPath), "/")
	for _, part := range parts {
		switch part {
		case "_removed", "removed", "archive", "archives", "archived", "deprecated", "legacy":
			return true, "archive"
		case "vendor", "third_party", "node_modules", "dist", "build", "out", "target", "coverage":
			return true, "generated_or_vendor"
		case "testdata", "fixtures", "mocks", "__pycache__":
			return true, "fixture"
		}
		if strings.HasPrefix(part, "generated") || strings.HasSuffix(part, "_generated") {
			return true, "generated_or_vendor"
		}
	}
	return false, ""
}

func isManifestFile(base string) bool {
	switch base {
	case "go.mod", "go.sum", "package.json", "pnpm-lock.yaml", "yarn.lock", "package-lock.json",
		"cargo.toml", "cargo.lock", "pyproject.toml", "requirements.txt", "pom.xml",
		"build.gradle", "settings.gradle", "dockerfile":
		return true
	default:
		return false
	}
}

func isTestLikePath(lowerPath string) bool {
	base := path.Base(lowerPath)
	return strings.Contains(lowerPath, "/test/") ||
		strings.Contains(lowerPath, "/tests/") ||
		strings.HasSuffix(base, "_test.go") ||
		strings.HasSuffix(base, "_test.cc") ||
		strings.HasSuffix(base, "_test.cpp") ||
		strings.HasSuffix(base, ".test.ts") ||
		strings.HasSuffix(base, ".test.tsx") ||
		strings.HasSuffix(base, ".spec.ts") ||
		strings.HasSuffix(base, ".spec.tsx")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func outputText(output *llm.GenerateOutput) string {
	if output == nil {
		return ""
	}
	return strings.TrimSpace(output.Text)
}

type wikiLLMResponse struct {
	Pages             []wikiLLMPage `json:"pages"`
	UpdatedPages      []wikiLLMPage `json:"updated_pages"`
	NewPages          []wikiLLMPage `json:"new_pages"`
	DeletedPageKeys   []string      `json:"deleted_page_keys"`
	UnchangedPageKeys []string      `json:"unchanged_page_keys"`
}

type wikiLLMPage struct {
	PageKey    string   `json:"page_key"`
	Title      string   `json:"title"`
	Kind       string   `json:"kind"`
	ParentKey  string   `json:"parent_key"`
	Path       string   `json:"path"`
	Markdown   string   `json:"markdown"`
	References []string `json:"references"`
}

func parseWikiLLMOutput(text string, input WikiBuildInput) ([]domaincodebase.RepositoryWikiPage, error) {
	text = strings.TrimSpace(stripMarkdownFence(text))
	if text == "" {
		return nil, fmt.Errorf("wiki llm returned empty output")
	}
	var parsed wikiLLMResponse
	if err := json.Unmarshal([]byte(text), &parsed); err != nil || len(parsed.Pages) == 0 {
		if err == nil && hasIncrementalWikiResponse(parsed) {
			pages := mergeWikiPages(input.ExistingPages, parsed, input)
			if len(pages) > 0 {
				return pages, nil
			}
		}
		if len(input.ExistingPages) > 0 {
			return normalizeExistingWikiPages(input.ExistingPages, input), nil
		}
		return fallbackWikiPageFromLLMText(text, input), nil
	}
	pages := make([]domaincodebase.RepositoryWikiPage, 0, len(parsed.Pages))
	for i, item := range parsed.Pages {
		page := normalizeWikiPage(item, input, i)
		if page.PageKey == "" || page.Markdown == "" {
			continue
		}
		pages = append(pages, page)
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("wiki llm returned no usable pages")
	}
	return ensureOverviewPage(pages, input), nil
}

func hasIncrementalWikiResponse(parsed wikiLLMResponse) bool {
	return len(parsed.UpdatedPages) > 0 ||
		len(parsed.NewPages) > 0 ||
		len(parsed.DeletedPageKeys) > 0 ||
		len(parsed.UnchangedPageKeys) > 0
}

func mergeWikiPages(existing []domaincodebase.RepositoryWikiPage, parsed wikiLLMResponse, input WikiBuildInput) []domaincodebase.RepositoryWikiPage {
	byKey := make(map[string]domaincodebase.RepositoryWikiPage, len(existing)+len(parsed.UpdatedPages)+len(parsed.NewPages))
	orderByKey := make(map[string]int, len(existing)+len(parsed.NewPages))
	for i, page := range normalizeExistingWikiPages(existing, input) {
		byKey[page.PageKey] = page
		orderByKey[page.PageKey] = i
	}
	deleted := map[string]bool{}
	for _, key := range parsed.DeletedPageKeys {
		normalized := normalizeWikiPageKey(key)
		if normalized != "" {
			deleted[normalized] = true
		}
	}
	nextOrder := len(orderByKey)
	for _, item := range append(parsed.UpdatedPages, parsed.NewPages...) {
		page := normalizeWikiPage(item, input, nextOrder)
		if page.PageKey == "" || page.Markdown == "" {
			continue
		}
		if existingOrder, ok := orderByKey[page.PageKey]; ok {
			page.SortOrder = existingOrder
		} else {
			orderByKey[page.PageKey] = nextOrder
			page.SortOrder = nextOrder
			nextOrder++
		}
		byKey[page.PageKey] = page
		delete(deleted, page.PageKey)
	}
	for key := range deleted {
		delete(byKey, key)
		delete(orderByKey, key)
	}
	pages := make([]domaincodebase.RepositoryWikiPage, 0, len(byKey))
	for key, page := range byKey {
		if deleted[key] || page.PageKey == "" || page.Markdown == "" {
			continue
		}
		pages = append(pages, page)
	}
	sort.SliceStable(pages, func(i, j int) bool {
		leftOrder := pages[i].SortOrder
		rightOrder := pages[j].SortOrder
		if leftOrder != rightOrder {
			return leftOrder < rightOrder
		}
		return pages[i].PageKey < pages[j].PageKey
	})
	for i := range pages {
		pages[i].SortOrder = i
	}
	return ensureOverviewPage(pages, input)
}

func normalizeExistingWikiPages(pages []domaincodebase.RepositoryWikiPage, input WikiBuildInput) []domaincodebase.RepositoryWikiPage {
	result := make([]domaincodebase.RepositoryWikiPage, 0, len(pages))
	for i, page := range pages {
		page.IndexID = safeIndexID(input.Index)
		page.RepoID = safeRepoID(input.Repository)
		page.PageKey = normalizeWikiPageKey(page.PageKey)
		page.ParentKey = normalizeWikiPageKey(page.ParentKey)
		if page.Kind == "" {
			page.Kind = domaincodebase.WikiPageKindOverview
		}
		if strings.TrimSpace(page.Title) == "" {
			page.Title = page.PageKey
		}
		page.Path = strings.TrimSpace(page.Path)
		if strings.TrimSpace(page.ReferencesJSON) == "" {
			page.ReferencesJSON = "[]"
		}
		page.SortOrder = i
		if page.TokenCount <= 0 {
			page.TokenCount = estimateTokenCount(page.Markdown)
		}
		if page.PageKey == "" || strings.TrimSpace(page.Markdown) == "" {
			continue
		}
		result = append(result, page)
	}
	return result
}

func normalizeWikiPage(item wikiLLMPage, input WikiBuildInput, order int) domaincodebase.RepositoryWikiPage {
	pageKey := normalizeWikiPageKey(item.PageKey)
	if pageKey == "" {
		pageKey = normalizeWikiPageKey(item.Title)
	}
	kind := normalizeWikiPageKind(item.Kind)
	title := strings.TrimSpace(item.Title)
	if title == "" {
		title = pageKey
	}
	refs, _ := json.Marshal(cleanStringList(item.References, 20))
	return domaincodebase.RepositoryWikiPage{
		IndexID:        safeIndexID(input.Index),
		RepoID:         safeRepoID(input.Repository),
		PageKey:        pageKey,
		ParentKey:      normalizeWikiPageKey(item.ParentKey),
		Kind:           kind,
		Title:          title,
		Path:           strings.TrimSpace(item.Path),
		SortOrder:      order,
		Markdown:       strings.TrimSpace(item.Markdown),
		ReferencesJSON: string(refs),
		TokenCount:     estimateTokenCount(item.Markdown),
	}
}

func fallbackWikiPageFromLLMText(text string, input WikiBuildInput) []domaincodebase.RepositoryWikiPage {
	return []domaincodebase.RepositoryWikiPage{{
		IndexID:    safeIndexID(input.Index),
		RepoID:     safeRepoID(input.Repository),
		PageKey:    "overview",
		Kind:       domaincodebase.WikiPageKindOverview,
		Title:      "Overview",
		SortOrder:  0,
		Markdown:   text,
		TokenCount: estimateTokenCount(text),
	}}
}

func ensureOverviewPage(pages []domaincodebase.RepositoryWikiPage, input WikiBuildInput) []domaincodebase.RepositoryWikiPage {
	for _, page := range pages {
		if page.PageKey == "overview" {
			return pages
		}
	}
	overview := buildSyntheticOverviewPage(input)
	return append([]domaincodebase.RepositoryWikiPage{overview}, pages...)
}

func buildSyntheticOverviewPage(input WikiBuildInput) domaincodebase.RepositoryWikiPage {
	title := "Overview"
	name := ""
	if input.Repository != nil {
		name = strings.TrimSpace(input.Repository.Name)
	}
	if name != "" {
		title = name + " Overview"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "Branch `%s` at `%s` contains %d indexed source files.\n", safeBranch(input.Index), input.CommitHash, len(input.FileSummaries))
	return domaincodebase.RepositoryWikiPage{
		IndexID:    safeIndexID(input.Index),
		RepoID:     safeRepoID(input.Repository),
		PageKey:    "overview",
		Kind:       domaincodebase.WikiPageKindOverview,
		Title:      title,
		SortOrder:  -1,
		Markdown:   b.String(),
		TokenCount: estimateTokenCount(b.String()),
	}
}

func normalizeWikiPageKey(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	value = strings.ReplaceAll(value, "\\", "/")
	value = strings.Trim(value, "/")
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		valid := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '/' || r == '_' || r == '-'
		if valid {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-_/")
}

func normalizeWikiPageKind(value string) domaincodebase.WikiPageKind {
	switch strings.TrimSpace(value) {
	case string(domaincodebase.WikiPageKindArchitecture):
		return domaincodebase.WikiPageKindArchitecture
	case string(domaincodebase.WikiPageKindModule):
		return domaincodebase.WikiPageKindModule
	case string(domaincodebase.WikiPageKindFile):
		return domaincodebase.WikiPageKindFile
	default:
		return domaincodebase.WikiPageKindOverview
	}
}

func wikiPageEmbedText(page domaincodebase.RepositoryWikiPage) string {
	return strings.TrimSpace(page.Title + "\n" + string(page.Kind) + "\n" + page.Path + "\n\n" + page.Markdown)
}

func stripMarkdownFence(text string) string {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "```") {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) < 2 {
		return text
	}
	if strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		return strings.TrimSpace(strings.Join(lines[1:len(lines)-1], "\n"))
	}
	return text
}

func cleanStringList(values []string, limit int) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = filepath.ToSlash(strings.TrimSpace(value))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result
}

func truncateString(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max]
}

func safeIndexID(index *domaincodebase.RepositoryIndex) uint {
	if index == nil {
		return 0
	}
	return index.ID
}

func safeRepoID(repo *domaincodebase.CodeRepository) uint {
	if repo == nil {
		return 0
	}
	return repo.ID
}

func safeBranch(index *domaincodebase.RepositoryIndex) string {
	if index == nil {
		return ""
	}
	return index.Branch
}
