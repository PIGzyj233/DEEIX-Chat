package codebase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/application/channel"
	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/llm"
)

var ErrWikiLLMNotConfigured = errors.New("wiki llm route not configured")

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
	GenerateWikiPages(ctx context.Context, input WikiBuildInput) ([]domaincodebase.RepositoryWikiPage, error)
}

type WikiBuildInput struct {
	Config        config.Config
	Repository    *domaincodebase.CodeRepository
	Index         *domaincodebase.RepositoryIndex
	CommitHash    string
	FileSummaries []domaincodebase.CodeUnit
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

func (s *LLMWikiSummarizer) GenerateWikiPages(ctx context.Context, input WikiBuildInput) ([]domaincodebase.RepositoryWikiPage, error) {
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
			{Role: "user", Content: buildWikiUserPrompt(input)},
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
	return pages, nil
}

func wikiSystemPrompt() string {
	return strings.TrimSpace(`You generate concise engineering wiki pages for a code repository.
Return JSON only. The schema is:
{"pages":[{"page_key":"overview","title":"Overview","kind":"overview|architecture|module|file","parent_key":"","path":"","markdown":"# Title\n...","references":["path/to/file.go"]}]}

Rules:
- Write operational, factual Markdown for engineers.
- Include an overview page and an architecture page when possible.
- Prefer module pages for important directories; do not create one page per file unless the repository is tiny.
- Every claim about implementation should cite source paths in plain text.
- Keep each page concise.`)
}

func buildWikiUserPrompt(input WikiBuildInput) string {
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
	fmt.Fprintf(&b, "Branch: %s\nCommit: %s\n\n", branch, input.CommitHash)
	b.WriteString("File summaries:\n")
	for _, summary := range compactWikiFileSummaries(input.FileSummaries, 100) {
		b.WriteString("- ")
		b.WriteString(summary)
		b.WriteByte('\n')
	}
	return truncateString(b.String(), 24000)
}

func compactWikiFileSummaries(units []domaincodebase.CodeUnit, limit int) []string {
	if len(units) == 0 {
		return nil
	}
	items := append([]domaincodebase.CodeUnit(nil), units...)
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].FilePath < items[j].FilePath
	})
	if len(items) > limit {
		items = items[:limit]
	}
	result := make([]string, 0, len(items))
	for _, unit := range items {
		text := strings.ReplaceAll(unit.Summary, "\n", " ")
		result = append(result, fmt.Sprintf("%s [%s]: %s", unit.FilePath, unit.Language, truncateString(text, 260)))
	}
	return result
}

func outputText(output *llm.GenerateOutput) string {
	if output == nil {
		return ""
	}
	return strings.TrimSpace(output.Text)
}

type wikiLLMResponse struct {
	Pages []wikiLLMPage `json:"pages"`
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
