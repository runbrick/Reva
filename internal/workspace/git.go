package workspace

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// GitCredentials holds per-operation authentication parameters. Secrets are
// passed via transient command flags/environment and never persisted to disk.
type GitCredentials struct {
	AuthType   AuthType
	Username   string
	Password   string // password for AuthHTTPS, or Personal Access Token for AuthPAT
	SSHKeyPath string
}

// GitStatus summarizes the Git state of a workspace directory.
type GitStatus struct {
	IsRepo      bool     `json:"isRepo"`
	Branch      string   `json:"branch,omitempty"`
	Ahead       int      `json:"ahead,omitempty"`
	Behind      int      `json:"behind,omitempty"`
	Modified    []string `json:"modified,omitempty"`
	Added       []string `json:"added,omitempty"`
	Deleted     []string `json:"deleted,omitempty"`
	Untracked   []string `json:"untracked,omitempty"`
	Conflicted  []string `json:"conflicted,omitempty"`
	DiffSummary string   `json:"diffSummary,omitempty"`
	Clean       bool     `json:"clean"`
}

// PullResult reports the outcome of a GitPull operation, including conflicts.
type PullResult struct {
	Output    string   `json:"output"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// ErrMergeConflict is returned when git pull leaves unmerged paths.
var ErrMergeConflict = errors.New("git merge conflict detected")

// GitInit initializes a local Git repository in dir (creating dir if needed).
func GitInit(ctx context.Context, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	_, err := runGit(ctx, dir, GitCredentials{}, "init")
	return err
}

// GitClone clones remoteURL into destDir using optional branch and credentials.
func GitClone(ctx context.Context, remoteURL, destDir, branch string, creds GitCredentials) error {
	remoteURL = strings.TrimSpace(remoteURL)
	if remoteURL == "" {
		return errors.New("remote URL is required")
	}
	if err := os.MkdirAll(filepath.Dir(destDir), 0o755); err != nil {
		return err
	}
	args := []string{"clone"}
	if b := strings.TrimSpace(branch); b != "" {
		args = append(args, "--branch", b)
	}
	args = append(args, "--", remoteURL, destDir)
	_, err := runGit(ctx, "", creds, args...)
	return err
}

// GitStatusInfo inspects the repository status and diff summary in dir.
func GitStatusInfo(ctx context.Context, dir string) (GitStatus, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return GitStatus{IsRepo: false, Clean: true}, nil
		}
		return GitStatus{}, err
	}
	out, err := runGit(ctx, dir, GitCredentials{}, "status", "--porcelain=v1", "--branch")
	if err != nil {
		return GitStatus{}, err
	}
	st := parsePorcelainStatus(out)
	st.IsRepo = true
	if diffStat, derr := runGit(ctx, dir, GitCredentials{}, "diff", "--stat"); derr == nil {
		st.DiffSummary = strings.TrimSpace(diffStat)
	}
	return st, nil
}

func parsePorcelainStatus(out string) GitStatus {
	st := GitStatus{}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			header := strings.TrimPrefix(line, "## ")
			if idx := strings.Index(header, "..."); idx >= 0 {
				st.Branch = header[:idx]
				rest := header[idx+3:]
				if lb := strings.Index(rest, "["); lb >= 0 {
					if rb := strings.Index(rest[lb:], "]"); rb > 0 {
						meta := rest[lb+1 : lb+rb]
						for _, part := range strings.Split(meta, ",") {
							part = strings.TrimSpace(part)
							if strings.HasPrefix(part, "ahead ") {
								st.Ahead, _ = strconv.Atoi(strings.TrimPrefix(part, "ahead "))
							} else if strings.HasPrefix(part, "behind ") {
								st.Behind, _ = strconv.Atoi(strings.TrimPrefix(part, "behind "))
							}
						}
					}
				}
			} else {
				st.Branch = strings.TrimPrefix(header, "No commits yet on ")
			}
			continue
		}
		if len(line) < 3 {
			continue
		}
		xy := line[:2]
		file := strings.TrimSpace(line[3:])
		switch {
		case xy == "UU" || xy == "AA" || xy == "DD" || xy == "AU" || xy == "UA" || xy == "DU" || xy == "UD":
			st.Conflicted = append(st.Conflicted, file)
		case xy == "??":
			st.Untracked = append(st.Untracked, file)
		case strings.Contains(xy, "D"):
			st.Deleted = append(st.Deleted, file)
		case strings.Contains(xy, "A"):
			st.Added = append(st.Added, file)
		default:
			st.Modified = append(st.Modified, file)
		}
	}
	st.Clean = len(st.Modified) == 0 && len(st.Added) == 0 && len(st.Deleted) == 0 && len(st.Untracked) == 0 && len(st.Conflicted) == 0
	return st
}

// GitCommit stages all changes in dir and creates a commit. Returns the short commit hash.
func GitCommit(ctx context.Context, dir, message, authorName, authorEmail string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", errors.New("commit message is required")
	}
	if _, err := runGit(ctx, dir, GitCredentials{}, "add", "-A"); err != nil {
		return "", err
	}
	args := make([]string, 0, 8)
	if name := strings.TrimSpace(authorName); name != "" {
		args = append(args, "-c", "user.name="+name)
	}
	if email := strings.TrimSpace(authorEmail); email != "" {
		args = append(args, "-c", "user.email="+email)
	}
	args = append(args, "commit", "-m", message)
	if _, err := runGit(ctx, dir, GitCredentials{}, args...); err != nil {
		return "", err
	}
	hash, err := runGit(ctx, dir, GitCredentials{}, "rev-parse", "--short", "HEAD")
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(hash), nil
}

// GitPush pushes the current or specified branch to remote (defaults to "origin").
func GitPush(ctx context.Context, dir, remote, branch string, creds GitCredentials) error {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		remote = "origin"
	}
	args := []string{"push", "--", remote}
	if b := strings.TrimSpace(branch); b != "" {
		args = append(args, b)
	}
	_, err := runGit(ctx, dir, creds, args...)
	return err
}

// GitPull pulls from remote (defaults to "origin") and reports any merge conflicts.
func GitPull(ctx context.Context, dir, remote, branch string, creds GitCredentials) (PullResult, error) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		remote = "origin"
	}
	args := []string{"pull", "--no-rebase", "--", remote}
	if b := strings.TrimSpace(branch); b != "" {
		args = append(args, b)
	}
	out, err := runGit(ctx, dir, creds, args...)
	res := PullResult{Output: strings.TrimSpace(out)}
	if err != nil {
		st, serr := GitStatusInfo(ctx, dir)
		if serr == nil && len(st.Conflicted) > 0 {
			res.Conflicts = st.Conflicted
			return res, ErrMergeConflict
		}
		return res, err
	}
	return res, nil
}

// GitResolveConflict resolves one conflicted file using strategy ("ours" or "theirs").
func GitResolveConflict(ctx context.Context, dir, file, strategy string) error {
	file = strings.TrimSpace(file)
	if file == "" {
		return errors.New("conflict file is required")
	}
	flag := "--ours"
	switch strategy {
	case "ours":
		flag = "--ours"
	case "theirs":
		flag = "--theirs"
	default:
		return fmt.Errorf("unknown conflict resolution strategy %q", strategy)
	}
	if _, err := runGit(ctx, dir, GitCredentials{}, "checkout", flag, "--", file); err != nil {
		return err
	}
	_, err := runGit(ctx, dir, GitCredentials{}, "add", "--", file)
	return err
}

// GitAbortMerge aborts an in-progress merge.
func GitAbortMerge(ctx context.Context, dir string) error {
	_, err := runGit(ctx, dir, GitCredentials{}, "merge", "--abort")
	return err
}

func runGit(ctx context.Context, dir string, creds GitCredentials, args ...string) (string, error) {
	fullArgs := make([]string, 0, len(args)+4)
	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")

	var secrets []string
	switch creds.AuthType {
	case AuthHTTPS, AuthPAT:
		if creds.Password != "" {
			user := creds.Username
			if user == "" && creds.AuthType == AuthPAT {
				user = "x-access-token"
			}
			token := base64.StdEncoding.EncodeToString([]byte(user + ":" + creds.Password))
			secrets = append(secrets, creds.Password, token)
			fullArgs = append(fullArgs, "-c", "credential.helper=", "-c", "http.extraHeader=Authorization: Basic "+token)
		}
	case AuthSSH:
		if key := expandSSHKeyPath(creds.SSHKeyPath); key != "" {
			env = append(env, "GIT_SSH_COMMAND=ssh -i "+posixShellQuote(key)+" -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new")
		}
	}
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	combined := strings.TrimSpace(stdout.String())
	if stderrStr := strings.TrimSpace(stderr.String()); stderrStr != "" {
		if combined != "" {
			combined += "\n" + stderrStr
		} else {
			combined = stderrStr
		}
	}
	combined = sanitizeGitOutput(combined, secrets...)
	if err != nil {
		if combined != "" {
			return combined, fmt.Errorf("git %s: %s", args[0], combined)
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return combined, nil
}

func expandSSHKeyPath(raw string) string {
	key := strings.TrimSpace(raw)
	if key == "" {
		return ""
	}
	if key == "~" || strings.HasPrefix(key, "~/") || strings.HasPrefix(key, `~\`) {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if key == "~" {
				key = home
			} else {
				key = filepath.Join(home, key[2:])
			}
		}
	}
	return key
}

func posixShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func sanitizeGitOutput(text string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "***")
		}
	}
	return text
}
