package codebase

import (
	"context"
	"crypto/sha1"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitClient 封装 git 操作，通过 os/exec 调用系统 git。
// SSH 私钥通过临时文件注入，用完即删。
type GitClient struct {
	baseDir string // 所有仓库克隆的根目录，如 ./data/repos
}

type RemoteRefs struct {
	DefaultBranch string
	Branches      []string
}

// NewGitClient 创建 GitClient。baseDir 是服务端存储克隆的根目录。
func NewGitClient(baseDir string) *GitClient {
	return &GitClient{baseDir: baseDir}
}

// CloneResult 包含克隆后的本地路径和 HEAD commit hash。
type CloneResult struct {
	LocalPath  string
	CommitHash string
}

// Clone 克隆远程仓库到 baseDir/{repoPublicID}。
// 使用 --filter=blob:none 实现 partial clone，减少初始下载体积。
func (g *GitClient) Clone(ctx context.Context, remoteURL, repoPublicID, sshKeyPEM string) (*CloneResult, error) {
	localPath := filepath.Join(g.baseDir, repoPublicID)
	if _, err := os.Stat(localPath); err == nil {
		// 目录已存在时仍补齐 submodule，兼容早期只 clone 主仓库的工作树。
		if err := g.syncSubmodules(ctx, localPath, sshKeyPEM); err != nil {
			return nil, err
		}
		hash, err := g.currentCommit(ctx, localPath, sshKeyPEM)
		if err != nil {
			return nil, err
		}
		return &CloneResult{LocalPath: localPath, CommitHash: hash}, nil
	}
	if err := os.MkdirAll(g.baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("git: mkdir baseDir: %w", err)
	}
	args := []string{"clone", "--filter=blob:none", "--no-checkout", remoteURL, localPath}
	if err := g.runGit(ctx, g.baseDir, sshKeyPEM, args...); err != nil {
		return nil, fmt.Errorf("git clone: %w", err)
	}
	branch, err := g.defaultBranch(ctx, localPath, sshKeyPEM)
	if err != nil {
		return nil, err
	}
	if err := g.Checkout(ctx, localPath, branch, sshKeyPEM); err != nil {
		return nil, err
	}
	hash, err := g.currentCommit(ctx, localPath, sshKeyPEM)
	if err != nil {
		return nil, err
	}
	return &CloneResult{LocalPath: localPath, CommitHash: hash}, nil
}

// Fetch 拉取远程最新内容（不更新工作树）。
func (g *GitClient) Fetch(ctx context.Context, localPath, sshKeyPEM string) error {
	if err := g.runGit(ctx, localPath, sshKeyPEM, "fetch", "--prune", "origin"); err != nil {
		return fmt.Errorf("git fetch: %w", err)
	}
	return nil
}

// LsRemote 读取远端 HEAD 与分支列表，用于不落库、不克隆的连通性预检。
func (g *GitClient) LsRemote(ctx context.Context, remoteURL, sshKeyPEM string) (*RemoteRefs, error) {
	if err := os.MkdirAll(g.baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("git: mkdir baseDir: %w", err)
	}
	out, err := g.outputGit(ctx, g.baseDir, sshKeyPEM, "ls-remote", "--symref", remoteURL, "HEAD", "refs/heads/*")
	if err != nil {
		return nil, fmt.Errorf("git ls-remote: %w", err)
	}
	refs, err := parseLsRemoteOutput(string(out))
	if err != nil {
		return nil, err
	}
	return refs, nil
}

// Checkout 将工作树切换到指定分支并 reset --hard 到远端。
func (g *GitClient) Checkout(ctx context.Context, localPath, branch, sshKeyPEM string) error {
	// 确保本地追踪分支存在
	_ = g.runGit(ctx, localPath, sshKeyPEM, "checkout", "-B", branch, "origin/"+branch)
	if err := g.runGit(ctx, localPath, sshKeyPEM, "reset", "--hard", "origin/"+branch); err != nil {
		return fmt.Errorf("git checkout %s: %w", branch, err)
	}
	if err := g.syncSubmodules(ctx, localPath, sshKeyPEM); err != nil {
		return err
	}
	return nil
}

// ChangedFiles 返回两个 commit 之间变化的文件路径列表。
// oldHash 为空时返回当前分支所有文件（全量模式）。
func (g *GitClient) ChangedFiles(ctx context.Context, localPath, oldHash, newHash string) ([]string, error) {
	var out []byte
	var err error
	if oldHash == "" {
		out, err = g.outputGit(ctx, localPath, "", "ls-files", "--cached")
	} else {
		out, err = g.outputGit(ctx, localPath, "", "diff", "--name-only", oldHash, newHash)
	}
	if err != nil {
		return nil, fmt.Errorf("git changed files: %w", err)
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

// CurrentCommit 返回当前工作树的 HEAD commit hash。
func (g *GitClient) CurrentCommit(ctx context.Context, localPath string) (string, error) {
	return g.currentCommit(ctx, localPath, "")
}

// ResolveRefCommit 返回指定 ref 的 commit hash，如 origin/main。
func (g *GitClient) ResolveRefCommit(ctx context.Context, localPath, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("git resolve ref: ref is required")
	}
	out, err := g.outputGit(ctx, localPath, "", "rev-parse", ref)
	if err != nil {
		return "", fmt.Errorf("git rev-parse %s: %w", ref, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// ListBranches 返回远程分支列表（去掉 origin/ 前缀）。
func (g *GitClient) ListBranches(ctx context.Context, localPath string) ([]string, error) {
	out, err := g.outputGit(ctx, localPath, "", "branch", "-r", "--format=%(refname:short)")
	if err != nil {
		return nil, fmt.Errorf("git list branches: %w", err)
	}
	var branches []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "origin/")
		if line != "" && line != "HEAD" {
			branches = append(branches, line)
		}
	}
	return branches, nil
}

// ReadFile 读取工作树内指定路径的文件内容。
func (g *GitClient) ReadFile(localPath, relPath string) ([]byte, error) {
	return os.ReadFile(filepath.Join(localPath, relPath))
}

// EnsureDetachedWorktree 为指定仓库分支准备独立的只读工作树。
func (g *GitClient) EnsureDetachedWorktree(
	ctx context.Context,
	localPath string,
	repoPublicID string,
	branch string,
	commit string,
	sshKeyPEM string,
) (string, error) {
	worktreePath := g.worktreePath(repoPublicID, branch)
	parentDir := filepath.Dir(worktreePath)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return "", fmt.Errorf("git worktree mkdir: %w", err)
	}
	_ = g.runGit(ctx, localPath, sshKeyPEM, "worktree", "prune")
	if _, gitErr := g.outputGit(ctx, worktreePath, "", "rev-parse", "--is-inside-work-tree"); gitErr == nil {
		if err := g.runGit(ctx, worktreePath, sshKeyPEM, "reset", "--hard", commit); err != nil {
			return "", fmt.Errorf("git worktree reset: %w", err)
		}
		if err := g.syncSubmodules(ctx, worktreePath, sshKeyPEM); err != nil {
			return "", err
		}
		return worktreePath, nil
	}
	if _, err := os.Stat(worktreePath); err == nil {
		if removeErr := os.RemoveAll(worktreePath); removeErr != nil {
			return "", fmt.Errorf("git worktree cleanup: %w", removeErr)
		}
	}
	if err := g.runGit(ctx, localPath, sshKeyPEM, "worktree", "add", "--detach", "--force", worktreePath, commit); err != nil {
		return "", fmt.Errorf("git worktree add: %w", err)
	}
	if err := g.syncSubmodules(ctx, worktreePath, sshKeyPEM); err != nil {
		return "", err
	}
	return worktreePath, nil
}

// RemoveWorktrees 删除仓库关联的所有探索工作树目录。
func (g *GitClient) RemoveWorktrees(repoPublicID string) error {
	if strings.TrimSpace(repoPublicID) == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(g.worktreeRoot(), strings.TrimSpace(repoPublicID)))
}

// currentCommit 获取当前 HEAD 的完整 commit hash。
func (g *GitClient) currentCommit(ctx context.Context, localPath, sshKeyPEM string) (string, error) {
	out, err := g.outputGit(ctx, localPath, sshKeyPEM, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (g *GitClient) defaultBranch(ctx context.Context, localPath, sshKeyPEM string) (string, error) {
	out, err := g.outputGit(ctx, localPath, sshKeyPEM, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		return "", fmt.Errorf("git default branch: %w", err)
	}
	branch := strings.TrimSpace(string(out))
	branch = strings.TrimPrefix(branch, "origin/")
	if branch == "" {
		return "", fmt.Errorf("git default branch: empty origin HEAD")
	}
	return branch, nil
}

func (g *GitClient) syncSubmodules(ctx context.Context, localPath, sshKeyPEM string) error {
	if err := g.runGit(ctx, localPath, sshKeyPEM, "submodule", "sync", "--recursive"); err != nil {
		return fmt.Errorf("git submodule sync: %w", err)
	}
	err := g.runGit(ctx, localPath, sshKeyPEM, "submodule", "update", "--init", "--recursive", "--filter=blob:none", "--jobs=4")
	if err == nil {
		return nil
	}
	if !isUnsupportedSubmoduleFilterError(err) {
		return fmt.Errorf("git submodule update: %w", err)
	}
	if fallbackErr := g.runGit(ctx, localPath, sshKeyPEM, "submodule", "update", "--init", "--recursive", "--jobs=4"); fallbackErr != nil {
		return fmt.Errorf("git submodule update: %w", fallbackErr)
	}
	return nil
}

func isUnsupportedSubmoduleFilterError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "filter") &&
		(strings.Contains(msg, "unknown option") ||
			strings.Contains(msg, "usage:") ||
			strings.Contains(msg, "unrecognized option"))
}

// runGit 执行 git 命令，不捕获输出。
func (g *GitClient) runGit(ctx context.Context, dir, sshKeyPEM string, args ...string) error {
	_, err := g.outputGit(ctx, dir, sshKeyPEM, args...)
	return err
}

// outputGit 执行 git 命令并返回标准输出。
func (g *GitClient) outputGit(ctx context.Context, dir, sshKeyPEM string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if sshKeyPEM != "" {
		keyFile, err := writeTempSSHKey(sshKeyPEM)
		if err != nil {
			return nil, err
		}
		defer os.Remove(keyFile)
		cmd.Env = append(os.Environ(),
			fmt.Sprintf("GIT_SSH_COMMAND=ssh -i %s -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null", keyFile),
		)
	} else {
		cmd.Env = os.Environ()
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %v: %w\n%s", args, err, string(out))
	}
	return out, nil
}

// writeTempSSHKey 将 SSH 私钥写入临时文件（权限 0600），返回文件路径。
func writeTempSSHKey(pemContent string) (string, error) {
	normalized, err := normalizeSSHPrivateKey(pemContent)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp("", "deeix-ssh-key-*")
	if err != nil {
		return "", fmt.Errorf("create temp ssh key: %w", err)
	}
	if err = os.Chmod(f.Name(), 0o600); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	if _, err = f.WriteString(normalized); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	_ = f.Close()
	return f.Name(), nil
}

func normalizeSSHPrivateKey(raw string) (string, error) {
	key := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	if len(key) >= 2 {
		first := key[0]
		last := key[len(key)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') || (first == '`' && last == '`') {
			key = strings.TrimSpace(key[1 : len(key)-1])
		}
	}
	if key == "" {
		return "", fmt.Errorf("ssh private key is empty")
	}
	if strings.HasPrefix(key, "ssh-ed25519 ") ||
		strings.HasPrefix(key, "ssh-rsa ") ||
		strings.HasPrefix(key, "ecdsa-sha2-") ||
		strings.Contains(key, " PUBLIC KEY-----") {
		return "", fmt.Errorf("ssh key must be a private key, not a public key")
	}
	key = strings.ReplaceAll(key, `\r\n`, "\n")
	key = strings.ReplaceAll(key, `\n`, "\n")
	key = strings.ReplaceAll(key, `\r`, "\n")
	key = strings.ReplaceAll(key, "\r\n", "\n")
	key = strings.ReplaceAll(key, "\r", "\n")
	key = strings.TrimSpace(key)
	if !strings.Contains(key, "-----BEGIN ") || !strings.Contains(key, "PRIVATE KEY-----") {
		return "", fmt.Errorf("ssh key must be a PEM/OpenSSH private key")
	}
	return key + "\n", nil
}

func (g *GitClient) worktreeRoot() string {
	return filepath.Join(g.baseDir, "_worktrees")
}

func (g *GitClient) worktreePath(repoPublicID string, branch string) string {
	return filepath.Join(g.worktreeRoot(), strings.TrimSpace(repoPublicID), sanitizeWorktreeSegment(branch))
}

func sanitizeWorktreeSegment(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "default"
	}
	var builder strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			builder.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			builder.WriteRune(r + ('a' - 'A'))
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '-' || r == '_':
			builder.WriteRune(r)
		default:
			builder.WriteRune('-')
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		slug = "branch"
	}
	sum := sha1.Sum([]byte(value))
	hashSuffix := fmt.Sprintf("%x", sum[:4])
	if len(slug) > 48 {
		slug = slug[:48]
	}
	return slug + "-" + hashSuffix
}

func parseLsRemoteOutput(raw string) (*RemoteRefs, error) {
	var defaultBranch string
	seen := make(map[string]bool)
	branches := make([]string, 0)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 2 {
			continue
		}
		if strings.HasPrefix(parts[0], "ref: ") && parts[1] == "HEAD" {
			defaultBranch = strings.TrimPrefix(strings.TrimSpace(parts[0]), "ref: refs/heads/")
			continue
		}
		ref := strings.TrimPrefix(parts[1], "refs/heads/")
		if ref != parts[1] && ref != "" && !seen[ref] {
			seen[ref] = true
			branches = append(branches, ref)
		}
	}
	if len(branches) == 0 {
		return nil, fmt.Errorf("git ls-remote: no remote branches found")
	}
	if defaultBranch == "" {
		defaultBranch = branches[0]
	}
	return &RemoteRefs{DefaultBranch: defaultBranch, Branches: branches}, nil
}
