package codebase

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	domaincodebase "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/codebase"
	"go.uber.org/zap"
)

const repoToolFetchTTL = 15 * time.Second

type repoToolFetchState struct {
	RequestID string
	FetchedAt time.Time
}

type grepRepositoryInput struct {
	RootPath   string
	Path       string
	Pattern    string
	Glob       string
	IgnoreCase bool
	Literal    bool
	Context    int
	Limit      int
}

type grepRepositoryMatch struct {
	Path string
	Line int
	Kind string
	Text string
}

func normalizeToolReferences(refs []ToolReference) []ToolReference {
	if len(refs) == 0 {
		return nil
	}
	result := make([]ToolReference, 0, len(refs))
	seen := map[string]struct{}{}
	for _, ref := range refs {
		repoID := strings.TrimSpace(ref.RepositoryID)
		if strings.TrimSpace(ref.Type) != "code_repository" || repoID == "" {
			continue
		}
		branch := strings.TrimSpace(ref.Branch)
		key := repoID + "\x00" + branch
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, ToolReference{
			Type:         "code_repository",
			RepositoryID: repoID,
			Branch:       branch,
		})
	}
	return result
}

func (s *Service) resolveToolTargets(ctx context.Context, userID uint, refs []ToolReference) ([]repoToolTarget, error) {
	refs = normalizeToolReferences(refs)
	if len(refs) == 0 {
		return nil, nil
	}
	targets := make([]repoToolTarget, 0, len(refs))
	for _, ref := range refs {
		repo, err := s.GetRepository(ctx, userID, ref.RepositoryID)
		if err != nil || repo == nil {
			continue
		}
		branch := strings.TrimSpace(ref.Branch)
		if branch == "" {
			branch = strings.TrimSpace(repo.DefaultBranch)
		}
		if branch == "" {
			continue
		}
		if len(repo.AllowedBranches) > 0 && !isBranchAllowed(branch, repo.AllowedBranches) {
			continue
		}
		targets = append(targets, repoToolTarget{
			Key:            buildToolTargetKey(repo.Name, repo.PublicID, branch),
			RepositoryID:   repo.PublicID,
			RepositoryName: repo.Name,
			Branch:         branch,
		})
	}
	sort.Slice(targets, func(i, j int) bool {
		left := strings.ToLower(targets[i].RepositoryName)
		right := strings.ToLower(targets[j].RepositoryName)
		if left != right {
			return left < right
		}
		return strings.ToLower(targets[i].Branch) < strings.ToLower(targets[j].Branch)
	})
	return targets, nil
}

func buildToolTargetKey(repoName string, repoID string, branch string) string {
	name := strings.TrimSpace(repoName)
	if name == "" {
		name = strings.TrimSpace(repoID)
	}
	shortID := strings.TrimSpace(repoID)
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	return fmt.Sprintf("%s [%s] :: %s :: %s", name, shortID, strings.TrimSpace(branch), strings.TrimSpace(repoID))
}

func parseToolTargetKey(raw string) (string, string, error) {
	value := strings.TrimSpace(raw)
	lastSep := strings.LastIndex(value, " :: ")
	if lastSep <= 0 {
		return "", "", fmt.Errorf("invalid repository target %q", value)
	}
	repoID := strings.TrimSpace(value[lastSep+4:])
	prefix := value[:lastSep]
	secondSep := strings.LastIndex(prefix, " :: ")
	if secondSep <= 0 {
		return "", "", fmt.Errorf("invalid repository target %q", value)
	}
	branch := strings.TrimSpace(prefix[secondSep+4:])
	if repoID == "" || branch == "" {
		return "", "", fmt.Errorf("invalid repository target %q", value)
	}
	return repoID, branch, nil
}

func (s *Service) prepareToolWorkspace(
	ctx context.Context,
	userID uint,
	targetKey string,
	requestID string,
) (*repoToolWorkspace, error) {
	repoID, branch, err := parseToolTargetKey(targetKey)
	if err != nil {
		return nil, err
	}
	repo, err := s.GetRepository(ctx, userID, repoID)
	if err != nil || repo == nil {
		return nil, ErrRepoNotFound
	}
	if len(repo.AllowedBranches) > 0 && !isBranchAllowed(branch, repo.AllowedBranches) {
		return nil, ErrBranchNotAllowed
	}
	cfg := s.cfg.Snapshot()
	sshKeyPEM, err := decryptSSHKey(repo.SSHKeyEnc, cfg.DataEncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt ssh key: %w", err)
	}
	if err := s.ensureToolRepositoryFetched(ctx, repo, sshKeyPEM, requestID); err != nil {
		return nil, err
	}
	commit, err := s.gitClient.ResolveRefCommit(ctx, repo.LocalPath, "origin/"+branch)
	if err != nil {
		commit, err = s.gitClient.ResolveRefCommit(ctx, repo.LocalPath, branch)
		if err != nil {
			return nil, fmt.Errorf("resolve branch %s: %w", branch, err)
		}
	}
	var rootPath string
	err = s.withToolLock("tool-worktree:"+repo.PublicID+":"+branch, func() error {
		worktreePath, worktreeErr := s.gitClient.EnsureDetachedWorktree(ctx, repo.LocalPath, repo.PublicID, branch, commit, sshKeyPEM)
		if worktreeErr != nil {
			return worktreeErr
		}
		rootPath = worktreePath
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &repoToolWorkspace{
		Target: repoToolTarget{
			Key:            targetKey,
			RepositoryID:   repo.PublicID,
			RepositoryName: repo.Name,
			Branch:         branch,
		},
		RootPath:   rootPath,
		CommitHash: commit,
	}, nil
}

func (s *Service) ensureToolRepositoryFetched(
	ctx context.Context,
	repo *domaincodebase.CodeRepository,
	sshKeyPEM string,
	requestID string,
) error {
	if repo == nil {
		return ErrRepoNotFound
	}
	return s.withToolLock("tool-fetch:"+repo.PublicID, func() error {
		if strings.TrimSpace(repo.LocalPath) == "" {
			return fmt.Errorf("repository %s has no local path", repo.PublicID)
		}
		if _, err := os.Stat(repo.LocalPath); err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("stat repository path: %w", err)
			}
			if _, cloneErr := s.gitClient.Clone(ctx, repo.RemoteURL, repo.PublicID, sshKeyPEM); cloneErr != nil {
				return cloneErr
			}
			s.toolFetches.Store(repo.PublicID, repoToolFetchState{
				RequestID: strings.TrimSpace(requestID),
				FetchedAt: time.Now(),
			})
			return nil
		}
		if stateValue, ok := s.toolFetches.Load(repo.PublicID); ok {
			if state, ok := stateValue.(repoToolFetchState); ok {
				if sameFetchWindow(state, strings.TrimSpace(requestID), time.Now()) {
					return nil
				}
			}
		}
		if err := s.gitClient.Fetch(ctx, repo.LocalPath, sshKeyPEM); err != nil {
			if s.log != nil {
				s.log.Warn("tool fetch failed, using existing local repository",
					zap.String("public_id", repo.PublicID),
					zap.Error(err))
			}
			return nil
		}
		s.toolFetches.Store(repo.PublicID, repoToolFetchState{
			RequestID: strings.TrimSpace(requestID),
			FetchedAt: time.Now(),
		})
		return nil
	})
}

func sameFetchWindow(state repoToolFetchState, requestID string, now time.Time) bool {
	if !state.FetchedAt.IsZero() && now.Sub(state.FetchedAt) > repoToolFetchTTL {
		return false
	}
	if requestID == "" {
		return !state.FetchedAt.IsZero()
	}
	return requestID == strings.TrimSpace(state.RequestID)
}

func (s *Service) withToolLock(key string, fn func() error) error {
	if fn == nil {
		return nil
	}
	created := &sync.Mutex{}
	actual, _ := s.toolLocks.LoadOrStore(strings.TrimSpace(key), created)
	lock, ok := actual.(*sync.Mutex)
	if !ok {
		lock = created
	}
	lock.Lock()
	defer lock.Unlock()
	return fn()
}

func resolveWorkspacePath(rootPath string, rawPath string) (string, string, error) {
	root := strings.TrimSpace(rootPath)
	if root == "" {
		return "", "", fmt.Errorf("repository workspace root is empty")
	}
	relative := strings.TrimSpace(rawPath)
	if relative == "" || relative == "." {
		return root, ".", nil
	}
	if strings.ContainsRune(relative, 0) {
		return "", "", fmt.Errorf("invalid repository path")
	}
	clean := filepath.Clean(filepath.FromSlash(relative))
	if filepath.IsAbs(clean) {
		return "", "", fmt.Errorf("repository path must be relative")
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("repository path %q escapes the repository root", relative)
	}
	fullPath := filepath.Join(root, clean)
	rel, err := filepath.Rel(root, fullPath)
	if err != nil {
		return "", "", fmt.Errorf("resolve repository path %q: %w", relative, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf("repository path %q escapes the repository root", relative)
	}
	return fullPath, filepath.ToSlash(rel), nil
}

func looksLikeBinaryContent(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	if !utf8.Valid(sample) {
		return true
	}
	controlChars := 0
	for _, b := range sample {
		if (b < 32 || b == 127) && b != '\n' && b != '\r' && b != '\t' {
			controlChars++
		}
	}
	return controlChars > len(sample)/20
}

func (s *Service) findRepositoryPaths(
	ctx context.Context,
	rootPath string,
	scopePath string,
	query string,
	glob string,
	limit int,
) ([]string, int, string, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil, 0, "", fmt.Errorf("find query is required")
	}
	files, engine, err := listRepositoryFiles(ctx, rootPath, scopePath, glob)
	if err != nil {
		return nil, 0, engine, err
	}
	results := make([]string, 0, limit)
	total := 0
	for _, item := range files {
		if !strings.Contains(strings.ToLower(item), query) {
			continue
		}
		total++
		if len(results) < limit {
			results = append(results, item)
		}
	}
	return results, total, engine, nil
}

func listRepositoryFiles(ctx context.Context, rootPath string, scopePath string, glob string) ([]string, string, error) {
	fullScopePath, relativeScopePath, err := resolveWorkspacePath(rootPath, scopePath)
	if err != nil {
		return nil, "", err
	}
	if info, err := os.Stat(fullScopePath); err != nil {
		return nil, "", fmt.Errorf("stat path %q: %w", relativeScopePath, err)
	} else if !info.IsDir() {
		if err := matchRepositoryGlob(relativeScopePath, glob); err != nil {
			return nil, "", err
		}
		if glob != "" && !globMatches(relativeScopePath, glob) {
			return nil, "filesystem", nil
		}
		return []string{relativeScopePath}, "filesystem", nil
	}
	if hasRipgrep() {
		items, err := listRepositoryFilesWithRipgrep(ctx, rootPath, relativeScopePath, glob)
		if err == nil {
			return items, "ripgrep", nil
		}
	}
	items := make([]string, 0, 64)
	err = filepath.WalkDir(fullScopePath, func(pathValue string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(rootPath, pathValue)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == ".git" || strings.HasPrefix(relative, ".git/") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if err := matchRepositoryGlob(relative, glob); err != nil {
			return err
		}
		if glob != "" && !globMatches(relative, glob) {
			return nil
		}
		items = append(items, relative)
		return nil
	})
	if err != nil {
		return nil, "filesystem", err
	}
	sort.Strings(items)
	return items, "filesystem", nil
}

func hasRipgrep() bool {
	_, err := exec.LookPath("rg")
	return err == nil
}

func listRepositoryFilesWithRipgrep(
	ctx context.Context,
	rootPath string,
	scopePath string,
	glob string,
) ([]string, error) {
	args := []string{"--files", "--hidden", "-g", "!.git"}
	if strings.TrimSpace(glob) != "" {
		args = append(args, "-g", strings.TrimSpace(glob))
	}
	if scopePath != "." {
		args = append(args, scopePath)
	} else {
		args = append(args, ".")
	}
	cmd := exec.CommandContext(ctx, "rg", args...)
	cmd.Dir = rootPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return nil, nil
		}
		return nil, fmt.Errorf("rg --files failed: %s", strings.TrimSpace(string(out)))
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n")
	items := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			items = append(items, filepath.ToSlash(line))
		}
	}
	sort.Strings(items)
	return items, nil
}

func matchRepositoryGlob(relativePath string, glob string) error {
	if strings.TrimSpace(glob) == "" {
		return nil
	}
	_, err := path.Match(strings.TrimSpace(glob), relativePath)
	return err
}

func globMatches(relativePath string, glob string) bool {
	if strings.TrimSpace(glob) == "" {
		return true
	}
	matched, err := path.Match(strings.TrimSpace(glob), relativePath)
	return err == nil && matched
}

func (s *Service) grepRepository(
	ctx context.Context,
	input grepRepositoryInput,
) ([]grepRepositoryMatch, int, bool, string, error) {
	if strings.TrimSpace(input.Pattern) == "" {
		return nil, 0, false, "", fmt.Errorf("grep pattern is required")
	}
	if hasRipgrep() {
		matches, count, truncated, err := grepRepositoryWithRipgrep(ctx, input)
		if err == nil {
			return matches, count, truncated, "ripgrep", nil
		}
	}
	matches, count, truncated, err := grepRepositoryFallback(ctx, input)
	return matches, count, truncated, "filesystem", err
}

func grepRepositoryWithRipgrep(
	ctx context.Context,
	input grepRepositoryInput,
) ([]grepRepositoryMatch, int, bool, error) {
	args := []string{"--json", "--line-number", "--color", "never", "--hidden", "-g", "!.git"}
	if input.IgnoreCase {
		args = append(args, "-i")
	}
	if input.Literal {
		args = append(args, "-F")
	}
	if input.Context > 0 {
		args = append(args, "-C", strconv.Itoa(input.Context))
	}
	if strings.TrimSpace(input.Glob) != "" {
		args = append(args, "-g", strings.TrimSpace(input.Glob))
	}
	args = append(args, strings.TrimSpace(input.Pattern))
	if input.Path != "." {
		args = append(args, input.Path)
	} else {
		args = append(args, ".")
	}
	cmd := exec.CommandContext(ctx, "rg", args...)
	cmd.Dir = input.RootPath
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return nil, 0, false, nil
		}
		return nil, 0, false, fmt.Errorf("ripgrep failed: %s", strings.TrimSpace(string(out)))
	}
	type rgEvent struct {
		Type string `json:"type"`
		Data struct {
			Path struct {
				Text string `json:"text"`
			} `json:"path"`
			Lines struct {
				Text string `json:"text"`
			} `json:"lines"`
			LineNumber int `json:"line_number"`
		} `json:"data"`
	}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	matches := make([]grepRepositoryMatch, 0, input.Limit)
	matchCount := 0
	truncated := false
	includeTrailingContext := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var event rgEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			continue
		}
		if event.Type != "match" && event.Type != "context" {
			continue
		}
		text := strings.TrimRight(event.Data.Lines.Text, "\r\n")
		pathValue := filepath.ToSlash(strings.TrimSpace(event.Data.Path.Text))
		if pathValue == "" {
			continue
		}
		if event.Type == "match" {
			if matchCount >= input.Limit {
				truncated = true
				includeTrailingContext = false
				continue
			}
			matchCount++
			includeTrailingContext = matchCount >= input.Limit
			matches = append(matches, grepRepositoryMatch{
				Path: pathValue,
				Line: event.Data.LineNumber,
				Kind: "match",
				Text: text,
			})
			continue
		}
		if matchCount == 0 {
			continue
		}
		if matchCount >= input.Limit && !includeTrailingContext {
			continue
		}
		if matchCount >= input.Limit {
			truncated = true
		}
		matches = append(matches, grepRepositoryMatch{
			Path: pathValue,
			Line: event.Data.LineNumber,
			Kind: "context",
			Text: text,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, false, err
	}
	return matches, matchCount, truncated || matchCount >= input.Limit, nil
}

func grepRepositoryFallback(
	ctx context.Context,
	input grepRepositoryInput,
) ([]grepRepositoryMatch, int, bool, error) {
	files, _, err := listRepositoryFiles(ctx, input.RootPath, input.Path, input.Glob)
	if err != nil {
		return nil, 0, false, err
	}
	matcher, err := compileFallbackPattern(input.Pattern, input.IgnoreCase, input.Literal)
	if err != nil {
		return nil, 0, false, err
	}
	matches := make([]grepRepositoryMatch, 0, input.Limit)
	matchCount := 0
	truncated := false
	for _, relativePath := range files {
		if matchCount >= input.Limit {
			break
		}
		fullPath, _, err := resolveWorkspacePath(input.RootPath, relativePath)
		if err != nil {
			return nil, 0, false, err
		}
		data, err := os.ReadFile(fullPath)
		if err != nil || looksLikeBinaryContent(data) {
			continue
		}
		lines := splitTextLines(string(data))
		matchedLines := make([]int, 0)
		for index, line := range lines {
			if matcher(line) {
				if matchCount >= input.Limit {
					truncated = true
					break
				}
				matchedLines = append(matchedLines, index)
				matchCount++
			}
		}
		if len(matchedLines) == 0 {
			continue
		}
		kindByLine := make(map[int]string, len(matchedLines))
		for _, matchedLine := range matchedLines {
			kindByLine[matchedLine] = "match"
			start := matchedLine - input.Context
			if start < 0 {
				start = 0
			}
			end := matchedLine + input.Context
			if end >= len(lines) {
				end = len(lines) - 1
			}
			for lineIndex := start; lineIndex <= end; lineIndex++ {
				if _, ok := kindByLine[lineIndex]; !ok {
					kindByLine[lineIndex] = "context"
				}
			}
		}
		orderedLines := make([]int, 0, len(kindByLine))
		for lineIndex := range kindByLine {
			orderedLines = append(orderedLines, lineIndex)
		}
		sort.Ints(orderedLines)
		for _, lineIndex := range orderedLines {
			matches = append(matches, grepRepositoryMatch{
				Path: relativePath,
				Line: lineIndex + 1,
				Kind: kindByLine[lineIndex],
				Text: lines[lineIndex],
			})
		}
	}
	return matches, matchCount, truncated || matchCount >= input.Limit, nil
}

func compileFallbackPattern(pattern string, ignoreCase bool, literal bool) (func(string) bool, error) {
	value := strings.TrimSpace(pattern)
	if literal {
		if ignoreCase {
			value = strings.ToLower(value)
			return func(line string) bool { return strings.Contains(strings.ToLower(line), value) }, nil
		}
		return func(line string) bool { return strings.Contains(line, value) }, nil
	}
	if ignoreCase {
		value = "(?i)" + value
	}
	compiled, err := regexp.Compile(value)
	if err != nil {
		return nil, fmt.Errorf("invalid grep pattern: %w", err)
	}
	return compiled.MatchString, nil
}
