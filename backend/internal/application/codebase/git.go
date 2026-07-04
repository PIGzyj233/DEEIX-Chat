package codebase

import (
	"context"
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
		// 目录已存在，直接返回路径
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

// currentCommit 获取当前 HEAD 的完整 commit hash。
func (g *GitClient) currentCommit(ctx context.Context, localPath, sshKeyPEM string) (string, error) {
	out, err := g.outputGit(ctx, localPath, sshKeyPEM, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("git rev-parse: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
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
			fmt.Sprintf("GIT_SSH_COMMAND=ssh -i %s -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null", keyFile),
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
	f, err := os.CreateTemp("", "deeix-ssh-key-*")
	if err != nil {
		return "", fmt.Errorf("create temp ssh key: %w", err)
	}
	if err = os.Chmod(f.Name(), 0o600); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	if _, err = f.WriteString(pemContent); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	_ = f.Close()
	return f.Name(), nil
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
