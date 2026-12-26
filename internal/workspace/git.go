package workspace

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gleam-ide/internal/procutil"
)

// GitChange represents a single changed file in git status.
type GitChange struct {
	Path   string `json:"path"`
	Status string `json:"status"` // "M", "A", "D", "??", "R"
	Staged bool   `json:"staged"`
}

// GitCommit represents an entry in git commit history.
type GitCommit struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

// GitStatus summarizes repository state for the IDE Source Control panel.
type GitStatus struct {
	Available     bool              `json:"available"`
	IsRepo        bool              `json:"isRepo"`
	Branch        string            `json:"branch"`
	Branches      []string          `json:"branches"`
	Changes       []GitChange       `json:"changes"`
	FileStatusMap map[string]string `json:"fileStatusMap"`
	RecentCommits []GitCommit       `json:"recentCommits"`
}

func runGit(dir string, args ...string) (string, error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("git is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gitBin, args...)
	procutil.HideWindow(cmd)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// GetGitStatus returns full Git state for the workspace directory.
func (m *Manager) GetGitStatus() GitStatus {
	st := GitStatus{
		FileStatusMap: map[string]string{},
	}
	if _, err := exec.LookPath("git"); err != nil {
		return st
	}
	st.Available = true

	inside, err := runGit(m.RootDir, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(inside) != "true" {
		return st
	}
	st.IsRepo = true

	if br, err := runGit(m.RootDir, "branch", "--show-current"); err == nil {
		st.Branch = strings.TrimSpace(br)
	}
	if st.Branch == "" {
		st.Branch = "main"
	}

	if brList, err := runGit(m.RootDir, "branch", "--format=%(refname:short)"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(brList), "\n") {
			b := strings.TrimSpace(line)
			if b != "" {
				st.Branches = append(st.Branches, b)
			}
		}
	}

	if raw, err := runGit(m.RootDir, "status", "--porcelain=v1", "-uall"); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
			if len(line) < 4 {
				continue
			}
			xy := line[:2]
			p := filepath.ToSlash(strings.Trim(strings.TrimSpace(line[3:]), `"`))
			if idx := strings.Index(p, " -> "); idx >= 0 {
				p = p[idx+4:]
			}
			x, y := xy[0], xy[1]
			if xy == "??" {
				st.Changes = append(st.Changes, GitChange{Path: p, Status: "U", Staged: false})
				st.FileStatusMap[p] = "U"
				continue
			}
			if x != ' ' && x != '?' {
				st.Changes = append(st.Changes, GitChange{Path: p, Status: string(x), Staged: true})
				st.FileStatusMap[p] = string(x)
			}
			if y != ' ' && y != '?' {
				st.Changes = append(st.Changes, GitChange{Path: p, Status: string(y), Staged: false})
				st.FileStatusMap[p] = string(y)
			}
		}
	}

	if logRaw, err := runGit(m.RootDir, "log", "-n", "15", "--pretty=format:%h|%an|%ar|%s"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(logRaw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.SplitN(line, "|", 4)
			if len(parts) == 4 {
				st.RecentCommits = append(st.RecentCommits, GitCommit{
					Hash:    parts[0],
					Author:  parts[1],
					Date:    parts[2],
					Subject: parts[3],
				})
			}
		}
	}

	return st
}

func (m *Manager) GitInit() error {
	if _, err := runGit(m.RootDir, "init"); err != nil {
		return err
	}
	return nil
}

func (m *Manager) GitStage(relPath string, stageAll bool) error {
	if stageAll {
		_, err := runGit(m.RootDir, "add", "-A")
		return err
	}
	_, err := runGit(m.RootDir, "add", "--", relPath)
	return err
}

func (m *Manager) GitUnstage(relPath string, unstageAll bool) error {
	if unstageAll {
		_, err := runGit(m.RootDir, "reset", "HEAD")
		return err
	}
	_, err := runGit(m.RootDir, "reset", "HEAD", "--", relPath)
	return err
}

func (m *Manager) GitDiscard(relPath string) error {
	_, err := runGit(m.RootDir, "checkout", "--", relPath)
	return err
}

func (m *Manager) GitDiff(relPath string, staged bool) (string, error) {
	args := []string{"diff"}
	if staged {
		args = append(args, "--cached")
	}
	if relPath != "" {
		args = append(args, "--", relPath)
	}
	return runGit(m.RootDir, args...)
}

func (m *Manager) GitCommit(message string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", fmt.Errorf("commit message cannot be empty")
	}
	// Ensure local fallback git identity if global git config is unset
	if name, err := runGit(m.RootDir, "config", "user.name"); err != nil || strings.TrimSpace(name) == "" {
		_, _ = runGit(m.RootDir, "config", "user.name", "Gleam Developer")
		_, _ = runGit(m.RootDir, "config", "user.email", "dev@gleam-studio.local")
	}
	return runGit(m.RootDir, "commit", "-m", message)
}

func (m *Manager) GitCheckout(branch string, create bool) error {
	if create {
		_, err := runGit(m.RootDir, "checkout", "-b", branch)
		return err
	}
	_, err := runGit(m.RootDir, "checkout", branch)
	return err
}
