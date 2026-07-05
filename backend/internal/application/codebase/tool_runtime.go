package codebase

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/llm"
)

const (
	readOnlyToolLS   = "repo_ls"
	readOnlyToolFind = "repo_find"
	readOnlyToolGrep = "repo_grep"
	readOnlyToolRead = "repo_read"

	defaultRepoLSEntryLimit   = 100
	maxRepoLSEntryLimit       = 200
	defaultRepoFindEntryLimit = 100
	maxRepoFindEntryLimit     = 200
	defaultRepoReadLineLimit  = 200
	maxRepoReadLineLimit      = 400
	defaultRepoGrepMatchLimit = 20
	maxRepoGrepMatchLimit     = 50
	maxRepoGrepContextLines   = 10
)

type ToolReference struct {
	Type         string
	RepositoryID string
	Branch       string
}

type ToolExecuteInput struct {
	UserID         uint
	ConversationID uint
	RequestID      string
	ToolName       string
	ArgumentsJSON  string
}

type repoToolTarget struct {
	Key            string
	RepositoryID   string
	RepositoryName string
	Branch         string
}

type repoToolWorkspace struct {
	Target     repoToolTarget
	RootPath   string
	CommitHash string
}

type repoLSEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
}

type repoFindResult struct {
	Path string `json:"path"`
}

type repoReadResult struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Content   string `json:"content"`
}

type repoGrepResult struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type repoLSArgs struct {
	Target string `json:"target"`
	Path   string `json:"path"`
	Limit  int    `json:"limit"`
}

type repoFindArgs struct {
	Target string `json:"target"`
	Query  string `json:"query"`
	Path   string `json:"path"`
	Glob   string `json:"glob"`
	Limit  int    `json:"limit"`
}

type repoReadArgs struct {
	Target string `json:"target"`
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

type repoGrepArgs struct {
	Target     string `json:"target"`
	Pattern    string `json:"pattern"`
	Path       string `json:"path"`
	Glob       string `json:"glob"`
	IgnoreCase bool   `json:"ignore_case"`
	Literal    bool   `json:"literal"`
	Context    int    `json:"context"`
	Limit      int    `json:"limit"`
}

// ResolveReadOnlyTools 为当前消息中引用的代码库构建只读探索工具。
func (s *Service) ResolveReadOnlyTools(
	ctx context.Context,
	userID uint,
	refs []ToolReference,
) ([]llm.ToolDefinition, error) {
	targets, err := s.resolveToolTargets(ctx, userID, refs)
	if err != nil || len(targets) == 0 {
		return nil, err
	}
	targetEnums := make([]string, 0, len(targets))
	for _, target := range targets {
		targetEnums = append(targetEnums, target.Key)
	}
	targetSummary := summarizeToolTargets(targets)
	return []llm.ToolDefinition{
		{
			Name:        readOnlyToolLS,
			Description: "List files and directories inside a referenced repository branch. Use this before reading specific files. " + targetSummary,
			InputSchema: mustMarshalToolSchema(map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{
						"type":        "string",
						"enum":        targetEnums,
						"description": "Repository branch target referenced in this conversation.",
					},
					"path": map[string]interface{}{
						"type":        "string",
						"description": "Optional repository-relative directory or file path. Defaults to the repository root.",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": fmt.Sprintf("Maximum entries to return. Defaults to %d and is capped at %d.", defaultRepoLSEntryLimit, maxRepoLSEntryLimit),
					},
				},
				"required": []string{"target"},
			}),
		},
		{
			Name:        readOnlyToolFind,
			Description: "Find repository file paths by filename or path fragment. Use this to locate candidate files before reading or grepping them. " + targetSummary,
			InputSchema: mustMarshalToolSchema(map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{
						"type":        "string",
						"enum":        targetEnums,
						"description": "Repository branch target referenced in this conversation.",
					},
					"query": map[string]interface{}{
						"type":        "string",
						"description": "Case-insensitive filename or path fragment to match.",
					},
					"path": map[string]interface{}{
						"type":        "string",
						"description": "Optional repository-relative directory to search within.",
					},
					"glob": map[string]interface{}{
						"type":        "string",
						"description": "Optional glob filter such as '*.go' or 'frontend/**'.",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": fmt.Sprintf("Maximum matching paths to return. Defaults to %d and is capped at %d.", defaultRepoFindEntryLimit, maxRepoFindEntryLimit),
					},
				},
				"required": []string{"target", "query"},
			}),
		},
		{
			Name:        readOnlyToolGrep,
			Description: "Search repository contents with ripgrep-style matching. Prefer this to find exact code locations, then use repo_read on the most relevant files. " + targetSummary,
			InputSchema: mustMarshalToolSchema(map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{
						"type":        "string",
						"enum":        targetEnums,
						"description": "Repository branch target referenced in this conversation.",
					},
					"pattern": map[string]interface{}{
						"type":        "string",
						"description": "Regular expression by default, or a literal string when literal=true.",
					},
					"path": map[string]interface{}{
						"type":        "string",
						"description": "Optional repository-relative directory or file path to narrow the search.",
					},
					"glob": map[string]interface{}{
						"type":        "string",
						"description": "Optional glob filter such as '*.ts' or 'backend/**/*.go'.",
					},
					"ignore_case": map[string]interface{}{
						"type":        "boolean",
						"description": "Set true for case-insensitive matching.",
					},
					"literal": map[string]interface{}{
						"type":        "boolean",
						"description": "Set true to search the pattern as a literal string instead of a regular expression.",
					},
					"context": map[string]interface{}{
						"type":        "integer",
						"description": fmt.Sprintf("Context lines to include around each match. Defaults to 0 and is capped at %d.", maxRepoGrepContextLines),
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": fmt.Sprintf("Maximum matching lines to return. Defaults to %d and is capped at %d.", defaultRepoGrepMatchLimit, maxRepoGrepMatchLimit),
					},
				},
				"required": []string{"target", "pattern"},
			}),
		},
		{
			Name:        readOnlyToolRead,
			Description: "Read a repository file from a specific branch. Use repo_find or repo_grep first to locate the right file, then read only the relevant window. " + targetSummary,
			InputSchema: mustMarshalToolSchema(map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"target": map[string]interface{}{
						"type":        "string",
						"enum":        targetEnums,
						"description": "Repository branch target referenced in this conversation.",
					},
					"path": map[string]interface{}{
						"type":        "string",
						"description": "Repository-relative file path.",
					},
					"offset": map[string]interface{}{
						"type":        "integer",
						"description": "Zero-based starting line offset. Defaults to 0.",
					},
					"limit": map[string]interface{}{
						"type":        "integer",
						"description": fmt.Sprintf("Maximum lines to return. Defaults to %d and is capped at %d.", defaultRepoReadLineLimit, maxRepoReadLineLimit),
					},
				},
				"required": []string{"target", "path"},
			}),
		},
	}, nil
}

// ExecuteReadOnlyTool 执行代码库只读探索工具。
func (s *Service) ExecuteReadOnlyTool(ctx context.Context, input ToolExecuteInput) (string, error) {
	switch strings.TrimSpace(input.ToolName) {
	case readOnlyToolLS:
		return s.executeReadOnlyLSTool(ctx, input)
	case readOnlyToolFind:
		return s.executeReadOnlyFindTool(ctx, input)
	case readOnlyToolGrep:
		return s.executeReadOnlyGrepTool(ctx, input)
	case readOnlyToolRead:
		return s.executeReadOnlyReadTool(ctx, input)
	default:
		return "", fmt.Errorf("unsupported codebase tool %q", strings.TrimSpace(input.ToolName))
	}
}

func (s *Service) executeReadOnlyLSTool(ctx context.Context, input ToolExecuteInput) (string, error) {
	var args repoLSArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(input.ArgumentsJSON)), &args); err != nil {
		return "", fmt.Errorf("decode repo_ls arguments: %w", err)
	}
	workspace, err := s.prepareToolWorkspace(ctx, input.UserID, args.Target, input.RequestID)
	if err != nil {
		return "", err
	}
	entryPath, relativePath, err := resolveWorkspacePath(workspace.RootPath, args.Path)
	if err != nil {
		return "", err
	}
	limit := clampPositiveInt(args.Limit, defaultRepoLSEntryLimit, maxRepoLSEntryLimit)
	info, err := os.Stat(entryPath)
	if err != nil {
		return "", fmt.Errorf("stat path %q: %w", relativePath, err)
	}
	entries := make([]repoLSEntry, 0)
	truncated := false
	if !info.IsDir() {
		entries = append(entries, repoLSEntry{Path: relativePath, Type: "file"})
	} else {
		items, err := os.ReadDir(entryPath)
		if err != nil {
			return "", fmt.Errorf("read directory %q: %w", relativePath, err)
		}
		sort.Slice(items, func(i, j int) bool {
			leftDir := items[i].IsDir()
			rightDir := items[j].IsDir()
			if leftDir != rightDir {
				return leftDir
			}
			return strings.ToLower(items[i].Name()) < strings.ToLower(items[j].Name())
		})
		for index, item := range items {
			if index >= limit {
				truncated = true
				break
			}
			childPath := item.Name()
			if relativePath != "." {
				childPath = relativePath + "/" + item.Name()
			}
			entryType := "file"
			if item.IsDir() {
				entryType = "dir"
			}
			entries = append(entries, repoLSEntry{Path: filepath.ToSlash(childPath), Type: entryType})
		}
	}
	return marshalToolResult(map[string]interface{}{
		"tool":          readOnlyToolLS,
		"target":        workspace.Target.Key,
		"repository":    workspace.Target.RepositoryName,
		"repository_id": workspace.Target.RepositoryID,
		"branch":        workspace.Target.Branch,
		"commit_hash":   workspace.CommitHash,
		"path":          relativePath,
		"entries":       entries,
		"truncated":     truncated,
	})
}

func (s *Service) executeReadOnlyFindTool(ctx context.Context, input ToolExecuteInput) (string, error) {
	var args repoFindArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(input.ArgumentsJSON)), &args); err != nil {
		return "", fmt.Errorf("decode repo_find arguments: %w", err)
	}
	workspace, err := s.prepareToolWorkspace(ctx, input.UserID, args.Target, input.RequestID)
	if err != nil {
		return "", err
	}
	_, relativePath, err := resolveWorkspacePath(workspace.RootPath, args.Path)
	if err != nil {
		return "", err
	}
	limit := clampPositiveInt(args.Limit, defaultRepoFindEntryLimit, maxRepoFindEntryLimit)
	matches, total, engine, err := s.findRepositoryPaths(ctx, workspace.RootPath, relativePath, strings.TrimSpace(args.Query), strings.TrimSpace(args.Glob), limit)
	if err != nil {
		return "", err
	}
	items := make([]repoFindResult, 0, len(matches))
	for _, match := range matches {
		items = append(items, repoFindResult{Path: match})
	}
	return marshalToolResult(map[string]interface{}{
		"tool":          readOnlyToolFind,
		"target":        workspace.Target.Key,
		"repository":    workspace.Target.RepositoryName,
		"repository_id": workspace.Target.RepositoryID,
		"branch":        workspace.Target.Branch,
		"commit_hash":   workspace.CommitHash,
		"path":          relativePath,
		"query":         strings.TrimSpace(args.Query),
		"glob":          strings.TrimSpace(args.Glob),
		"engine":        engine,
		"results":       items,
		"result_count":  total,
		"truncated":     total > len(items),
	})
}

func (s *Service) executeReadOnlyReadTool(ctx context.Context, input ToolExecuteInput) (string, error) {
	var args repoReadArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(input.ArgumentsJSON)), &args); err != nil {
		return "", fmt.Errorf("decode repo_read arguments: %w", err)
	}
	workspace, err := s.prepareToolWorkspace(ctx, input.UserID, args.Target, input.RequestID)
	if err != nil {
		return "", err
	}
	filePath, relativePath, err := resolveWorkspacePath(workspace.RootPath, args.Path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return "", fmt.Errorf("stat path %q: %w", relativePath, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("path %q is a directory; use repo_ls or repo_find first", relativePath)
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("read file %q: %w", relativePath, err)
	}
	if looksLikeBinaryContent(data) {
		return "", fmt.Errorf("path %q appears to be a binary file and cannot be read as text", relativePath)
	}
	lines := splitTextLines(string(data))
	offset := args.Offset
	if offset < 0 {
		offset = 0
	}
	limit := clampPositiveInt(args.Limit, defaultRepoReadLineLimit, maxRepoReadLineLimit)
	if offset > len(lines) {
		offset = len(lines)
	}
	end := offset + limit
	if end > len(lines) {
		end = len(lines)
	}
	content := strings.Join(lines[offset:end], "\n")
	startLine := 0
	if offset < end {
		startLine = offset + 1
	}
	return marshalToolResult(map[string]interface{}{
		"tool":          readOnlyToolRead,
		"target":        workspace.Target.Key,
		"repository":    workspace.Target.RepositoryName,
		"repository_id": workspace.Target.RepositoryID,
		"branch":        workspace.Target.Branch,
		"commit_hash":   workspace.CommitHash,
		"path":          relativePath,
		"start_line":    startLine,
		"end_line":      end,
		"total_lines":   len(lines),
		"truncated":     end < len(lines),
		"content":       content,
	})
}

func (s *Service) executeReadOnlyGrepTool(ctx context.Context, input ToolExecuteInput) (string, error) {
	var args repoGrepArgs
	if err := json.Unmarshal([]byte(strings.TrimSpace(input.ArgumentsJSON)), &args); err != nil {
		return "", fmt.Errorf("decode repo_grep arguments: %w", err)
	}
	workspace, err := s.prepareToolWorkspace(ctx, input.UserID, args.Target, input.RequestID)
	if err != nil {
		return "", err
	}
	_, relativePath, err := resolveWorkspacePath(workspace.RootPath, args.Path)
	if err != nil {
		return "", err
	}
	limit := clampPositiveInt(args.Limit, defaultRepoGrepMatchLimit, maxRepoGrepMatchLimit)
	contextLines := args.Context
	if contextLines < 0 {
		contextLines = 0
	}
	if contextLines > maxRepoGrepContextLines {
		contextLines = maxRepoGrepContextLines
	}
	matches, matchCount, truncated, engine, err := s.grepRepository(ctx, grepRepositoryInput{
		RootPath:   workspace.RootPath,
		Path:       relativePath,
		Pattern:    strings.TrimSpace(args.Pattern),
		Glob:       strings.TrimSpace(args.Glob),
		IgnoreCase: args.IgnoreCase,
		Literal:    args.Literal,
		Context:    contextLines,
		Limit:      limit,
	})
	if err != nil {
		return "", err
	}
	results := make([]repoGrepResult, 0, len(matches))
	for _, match := range matches {
		results = append(results, repoGrepResult{
			Path: match.Path,
			Line: match.Line,
			Kind: match.Kind,
			Text: match.Text,
		})
	}
	return marshalToolResult(map[string]interface{}{
		"tool":          readOnlyToolGrep,
		"target":        workspace.Target.Key,
		"repository":    workspace.Target.RepositoryName,
		"repository_id": workspace.Target.RepositoryID,
		"branch":        workspace.Target.Branch,
		"commit_hash":   workspace.CommitHash,
		"path":          relativePath,
		"pattern":       strings.TrimSpace(args.Pattern),
		"glob":          strings.TrimSpace(args.Glob),
		"ignore_case":   args.IgnoreCase,
		"literal":       args.Literal,
		"context":       contextLines,
		"engine":        engine,
		"matches":       results,
		"match_count":   matchCount,
		"truncated":     truncated,
		"next_step":     "Use repo_read with a specific file path to inspect the surrounding code in full.",
	})
}

func mustMarshalToolSchema(payload map[string]interface{}) json.RawMessage {
	raw, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return raw
}

func summarizeToolTargets(targets []repoToolTarget) string {
	if len(targets) == 0 {
		return ""
	}
	parts := make([]string, 0, len(targets))
	for _, target := range targets {
		label := strings.TrimSpace(target.RepositoryName)
		if label == "" {
			label = target.RepositoryID
		}
		parts = append(parts, fmt.Sprintf("%s@%s", label, target.Branch))
	}
	if len(parts) > 4 {
		parts = append(parts[:4], fmt.Sprintf("and %d more", len(parts)-4))
	}
	return "Available targets: " + strings.Join(parts, ", ") + "."
}

func clampPositiveInt(value int, fallback int, max int) int {
	if value <= 0 {
		value = fallback
	}
	if max > 0 && value > max {
		value = max
	}
	return value
}

func splitTextLines(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if normalized == "" {
		return nil
	}
	lines := strings.Split(normalized, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func marshalToolResult(payload map[string]interface{}) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal tool result: %w", err)
	}
	return string(raw), nil
}
