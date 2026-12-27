package workspace

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gleam-ide/internal/procutil"
)

// GitChange represents a single changed file in git status.
type GitChange struct {
	Path    string `json:"path"`
	OldPath string `json:"oldPath,omitempty"`
	Status  string `json:"status"` // "M", "A", "D", "U", "R", "UU"
	Staged  bool   `json:"staged"`
}

// GitCommit represents an entry in git commit history.
type GitCommit struct {
	Hash         string   `json:"hash"`
	FullHash     string   `json:"fullHash"`
	Parents      []string `json:"parents,omitempty"`
	Author       string   `json:"author"`
	Email        string   `json:"email,omitempty"`
	Date         string   `json:"date"`
	ShortDate    string   `json:"shortDate,omitempty"`
	ISO          string   `json:"iso,omitempty"`
	Subject      string   `json:"subject"`
	Refs         []string `json:"refs,omitempty"`
	FilesChanged int      `json:"filesChanged"`
	Additions    int      `json:"additions"`
	Deletions    int      `json:"deletions"`
}

// GitBranchInfo represents a local or remote Git branch.
type GitBranchInfo struct {
	Name       string `json:"name"`
	IsCurrent  bool   `json:"isCurrent"`
	IsRemote   bool   `json:"isRemote"`
	Upstream   string `json:"upstream,omitempty"`
	TrackInfo  string `json:"trackInfo,omitempty"` // e.g. "ahead 1, behind 2"
	LastHash   string `json:"lastHash,omitempty"`
	LastCommit string `json:"lastCommit,omitempty"`
	LastDate   string `json:"lastDate,omitempty"`
}

// GitRemoteInfo represents a configured Git remote (e.g. origin).
type GitRemoteInfo struct {
	Name     string `json:"name"`
	FetchURL string `json:"fetchUrl"`
	PushURL  string `json:"pushUrl"`
}

// GitStashEntry represents an entry in git stash list.
type GitStashEntry struct {
	Ref     string `json:"ref"`     // e.g. "stash@{0}"
	Index   int    `json:"index"`   // 0, 1, ...
	Branch  string `json:"branch"`  // branch where stashed
	Message string `json:"message"` // description
	Date    string `json:"date"`
}

// GitTagInfo represents a Git tag.
type GitTagInfo struct {
	Name    string `json:"name"`
	Hash    string `json:"hash"`
	Subject string `json:"subject,omitempty"`
	Date    string `json:"date,omitempty"`
}

// GitRepoInfo summarizes repository-level metadata and Git configuration.
type GitRepoInfo struct {
	Name         string `json:"name"`
	RootDir      string `json:"rootDir"`
	HeadHash     string `json:"headHash,omitempty"`
	HeadFullHash string `json:"headFullHash,omitempty"`
	Upstream     string `json:"upstream,omitempty"`
	Ahead        int    `json:"ahead"`
	Behind       int    `json:"behind"`
	TotalCommits int    `json:"totalCommits"`
	UserName     string `json:"userName"`
	UserEmail    string `json:"userEmail"`
	StateBanner  string `json:"stateBanner,omitempty"` // e.g. "MERGING", "REBASING"
}

// GitCommitFileStat summarizes a single file touched in a commit.
type GitCommitFileStat struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	Status    string `json:"status"` // "A", "M", "D", "R"
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Binary    bool   `json:"binary,omitempty"`
	Truncated bool   `json:"truncated,omitempty"`
	Patch     string `json:"patch"`
}

// GitCommitDetail holds full metadata, changed file stats, and optional per-file unified diffs for a single commit.
type GitCommitDetail struct {
	Hash           string              `json:"hash"`
	FullHash       string              `json:"fullHash"`
	Parents        []string            `json:"parents"`
	Author         string              `json:"author"`
	Email          string              `json:"email"`
	Date           string              `json:"date"`
	ISO            string              `json:"iso"`
	Refs           []string            `json:"refs,omitempty"`
	Subject        string              `json:"subject"`
	Body           string              `json:"body"`
	TotalAdditions int                 `json:"totalAdditions"`
	TotalDeletions int                 `json:"totalDeletions"`
	SummaryOnly    bool                `json:"summaryOnly,omitempty"`
	Files          []GitCommitFileStat `json:"files"`
}

// GitFileDiffResult holds a single file's bounded unified diff for a commit or working tree.
type GitFileDiffResult struct {
	Hash      string `json:"hash,omitempty"`
	Path      string `json:"path"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Diff      string `json:"diff"`
}

// GitStatus summarizes repository state for the IDE Source Control panel & Git Studio Center.
type GitStatus struct {
	Available        bool              `json:"available"`
	GitVersion       string            `json:"gitVersion,omitempty"`
	IsRepo           bool              `json:"isRepo"`
	Repo             GitRepoInfo       `json:"repo"`
	Branch           string            `json:"branch"`
	Branches         []string          `json:"branches"`
	BranchDetails    []GitBranchInfo   `json:"branchDetails"`
	RemoteBranches   []GitBranchInfo   `json:"remoteBranches"`
	Remotes          []GitRemoteInfo   `json:"remotes"`
	Stashes          []GitStashEntry   `json:"stashes"`
	Tags             []GitTagInfo      `json:"tags"`
	Changes          []GitChange       `json:"changes"`
	TotalChanges     int               `json:"totalChanges"`
	ChangesTruncated bool              `json:"changesTruncated,omitempty"`
	FileStatusMap    map[string]string `json:"fileStatusMap"`
	RecentCommits    []GitCommit       `json:"recentCommits"`
}

const (
	// Strict memory & process safety ceilings (VS Code-grade crash prevention)
	maxConcurrentGitProcs   = 3
	maxGitStdOutputBytes    = 1024 * 1024 // 1 MB hard ceiling on status/log/show metadata
	maxGitSingleDiffBytes   = 384 * 1024  // 384 KB hard ceiling on a single file's unified diff
	maxGitSingleDiffLines   = 1000        // Max unified diff lines returned for a single file
	maxGitSnapshotBytes     = 256 * 1024  // 256 KB hard ceiling on historical file snapshot preview
	maxGitStatusChanges     = 300         // Max working-tree change items serialized to UI at once
	gitStatusCoalesceWindow = 350 * time.Millisecond
)

var (
	// Global semaphore strictly bounding concurrent git.exe child processes across the entire IDE.
	gitProcSem = make(chan struct{}, maxConcurrentGitProcs)

	// Global mutation mutex preventing concurrent index.lock collisions on stage/commit/checkout/stash/sync.
	gitMutationMu sync.Mutex

	gitMetaOnce       sync.Once
	cachedGitBin      string
	cachedGitVer      string
	cachedGlobalName  string
	cachedGlobalEmail string

	gitRepoCacheMu      sync.RWMutex
	gitRepoCaches       = map[string]*repoGitMemo{}
	gitShowSummaryCache = map[string]*GitCommitDetail{}
	gitShowFullCache    = map[string]*GitCommitDetail{}

	gitStatusFlightMu sync.Mutex
	gitStatusSnapshots = map[string]cachedStatusSnap{}
)

type cachedStatusSnap struct {
	at     time.Time
	status GitStatus
}

type repoGitMemo struct {
	headFullHash  string
	refsDigest    string
	totalCommits  int
	recentCommits []GitCommit
	stashStatKey  string
	stashes       []GitStashEntry
}

// cappedBuffer streams process output up to limit bytes and silently discards any excess,
// guaranteeing that huge diffs or binary blobs can NEVER trigger heap exhaustion / OOM.
type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	origLen := len(p)
	if c.limit <= 0 {
		c.truncated = true
		return origLen, nil
	}
	rem := c.limit - c.buf.Len()
	if rem <= 0 {
		c.truncated = true
		return origLen, nil
	}
	if len(p) > rem {
		_, _ = c.buf.Write(p[:rem])
		c.truncated = true
		return origLen, nil
	}
	_, _ = c.buf.Write(p)
	return origLen, nil
}

func (c *cappedBuffer) String() string {
	return strings.ReplaceAll(c.buf.String(), "\r\n", "\n")
}

func isNonDiffableBinaryPath(relPath string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(relPath)))
	if ext == "" {
		return false
	}
	if IsKnownBinaryExt(ext) {
		return true
	}
	switch ext {
	case ".pdf", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".bmp",
		".exe~", ".bak", ".dmp", ".pack", ".idx":
		return true
	}
	lower := strings.ToLower(relPath)
	return strings.HasSuffix(lower, ".exe~") || strings.HasSuffix(lower, ".dll~")
}

func capUnifiedDiffLines(patch string, maxLines int) (string, bool) {
	if patch == "" || maxLines <= 0 {
		return patch, false
	}
	nlCount := 0
	for i := 0; i < len(patch); i++ {
		if patch[i] == '\n' {
			nlCount++
			if nlCount >= maxLines {
				return patch[:i+1] + "\n... (高速・省メモリ保護のため以降の差分行を省略しました)", true
			}
		}
	}
	return patch, false
}

func parseGlobalGitUserFast() (userName, userEmail string, hasInclude bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", "", false
	}
	data, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil {
		return "", "", false
	}
	curSection := ""
	for _, rawLine := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			curSection = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			if strings.HasPrefix(curSection, "include") {
				hasInclude = true
			}
			continue
		}
		if curSection != "user" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:eq]))
		v := strings.Trim(strings.TrimSpace(line[eq+1:]), `"`)
		if k == "name" {
			userName = v
		} else if k == "email" {
			userEmail = v
		}
	}
	return userName, userEmail, hasInclude
}

func initGitMetaOnce() {
	gitMetaOnce.Do(func() {
		bin, err := exec.LookPath("git")
		if err != nil {
			return
		}
		cachedGitBin = bin
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()

		verCmd := procutil.CommandContext(ctx, bin, "--version")
		var verOut cappedBuffer
		verOut.limit = 4096
		verCmd.Stdout = &verOut
		if err := verCmd.Run(); err == nil {
			cachedGitVer = strings.TrimSpace(verOut.String())
		}

		fastName, fastEmail, hasInclude := parseGlobalGitUserFast()
		cachedGlobalName = fastName
		cachedGlobalEmail = fastEmail
		if hasInclude || cachedGlobalName == "" || cachedGlobalEmail == "" {
			cfgCmd := procutil.CommandContext(ctx, bin, "config", "--global", "--get-regexp", `^user\.(name|email)$`)
			var cfgOut cappedBuffer
			cfgOut.limit = 16384
			cfgCmd.Stdout = &cfgOut
			if err := cfgCmd.Run(); err == nil {
				for _, ln := range strings.Split(cfgOut.String(), "\n") {
					ln = strings.TrimSpace(ln)
					if strings.HasPrefix(ln, "user.name ") {
						cachedGlobalName = strings.TrimSpace(strings.TrimPrefix(ln, "user.name "))
					} else if strings.HasPrefix(ln, "user.email ") {
						cachedGlobalEmail = strings.TrimSpace(strings.TrimPrefix(ln, "user.email "))
					}
				}
			}
		}
	})
}

// InvalidateGitStatusCache clears the short-TTL status snapshot for this workspace after file or Git mutations.
func (m *Manager) InvalidateGitStatusCache() {
	if m == nil {
		return
	}
	m.InvalidateSourceCache()
	clean := filepath.Clean(m.RootDir)
	gitStatusFlightMu.Lock()
	delete(gitStatusSnapshots, clean)
	if repoRoot, _, ok := findGitRootFast(clean); ok {
		delete(gitStatusSnapshots, filepath.Clean(repoRoot))
	}
	gitStatusFlightMu.Unlock()
}

func invalidateGitShowMemoForDir(rootDir string) {
	clean := filepath.Clean(rootDir)
	prefix := clean + "\x00"
	gitRepoCacheMu.Lock()
	for k := range gitShowSummaryCache {
		if strings.HasPrefix(k, prefix) {
			delete(gitShowSummaryCache, k)
		}
	}
	for k := range gitShowFullCache {
		if strings.HasPrefix(k, prefix) {
			delete(gitShowFullCache, k)
		}
	}
	delete(gitRepoCaches, clean)
	gitRepoCacheMu.Unlock()

	gitStatusFlightMu.Lock()
	delete(gitStatusSnapshots, clean)
	gitStatusFlightMu.Unlock()
}

func is40HexSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < 40; i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func resolveDotGitDir(repoRoot string) string {
	dotGit := filepath.Join(repoRoot, ".git")
	info, err := os.Stat(dotGit)
	if err != nil {
		return dotGit
	}
	if info.IsDir() {
		return dotGit
	}
	if data, err := os.ReadFile(dotGit); err == nil {
		line := strings.TrimSpace(string(data))
		if strings.HasPrefix(line, "gitdir:") {
			target := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
			if !filepath.IsAbs(target) {
				target = filepath.Join(repoRoot, target)
			}
			return filepath.Clean(target)
		}
	}
	return dotGit
}

// parseDotGitConfigFast reads remotes and user.name/user.email directly from .git/config in <0.05ms (zero subprocesses).
func parseDotGitConfigFast(gitDir string) (remotes []GitRemoteInfo, userName, userEmail string, ok bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "config"))
	if err != nil {
		return []GitRemoteInfo{}, cachedGlobalName, cachedGlobalEmail, false
	}
	remotesByName := map[string]*GitRemoteInfo{}
	var remoteOrder []string
	curSection := ""
	curRemote := ""

	for _, rawLine := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			hdr := strings.TrimSpace(line[1 : len(line)-1])
			curRemote = ""
			if strings.HasPrefix(hdr, "remote ") {
				curSection = "remote"
				q1 := strings.IndexByte(hdr, '"')
				q2 := strings.LastIndexByte(hdr, '"')
				if q1 >= 0 && q2 > q1 {
					curRemote = hdr[q1+1 : q2]
					if _, exists := remotesByName[curRemote]; !exists {
						remotesByName[curRemote] = &GitRemoteInfo{Name: curRemote}
						remoteOrder = append(remoteOrder, curRemote)
					}
				}
			} else {
				curSection = strings.ToLower(hdr)
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])
		val = strings.Trim(val, `"`)

		if curSection == "user" {
			if key == "name" {
				userName = val
			} else if key == "email" {
				userEmail = val
			}
		} else if curSection == "remote" && curRemote != "" {
			rm := remotesByName[curRemote]
			if key == "url" {
				rm.FetchURL = val
				if rm.PushURL == "" {
					rm.PushURL = val
				}
			} else if key == "pushurl" {
				rm.PushURL = val
			}
		}
	}

	if userName == "" {
		userName = cachedGlobalName
	}
	if userEmail == "" {
		userEmail = cachedGlobalEmail
	}
	out := make([]GitRemoteInfo, 0, len(remoteOrder))
	for _, n := range remoteOrder {
		out = append(out, *remotesByName[n])
	}
	return out, userName, userEmail, true
}

// runGitBounded executes git under the global process semaphore (max 3 concurrent processes),
// separates stdout from stderr warnings, enforces core.bigFileThreshold=2m & diff.renames=false
// so multi-MB binaries (e.g. gleam-ide.exe) are never decompressed/diffed, and caps buffered bytes.
func runGitBounded(parentCtx context.Context, dir string, timeout time.Duration, maxOutBytes int, args ...string) (string, bool, error) {
	initGitMetaOnce()
	gitBin := cachedGitBin
	if gitBin == "" {
		var err error
		gitBin, err = exec.LookPath("git")
		if err != nil {
			return "", false, fmt.Errorf("システムに Git がインストールされていません")
		}
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	// Acquire bounded process slot (prevents Windows process-table / Desktop-Heap storms!)
	select {
	case gitProcSem <- struct{}{}:
		defer func() { <-gitProcSem }()
	case <-ctx.Done():
		return "", false, ctx.Err()
	}

	if maxOutBytes <= 0 {
		maxOutBytes = maxGitStdOutputBytes
	}

	fullArgs := append([]string{
		"-c", "core.quotepath=false",
		"-c", "i18n.logOutputEncoding=utf-8",
		"-c", "core.fsmonitor=false",
		"-c", "gc.auto=0",
		"-c", "core.bigFileThreshold=2m",
		"-c", "diff.renames=false",
	}, args...)

	cmd := procutil.CommandContext(ctx, gitBin, fullArgs...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader("")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C.UTF-8")

	stdoutBuf := &cappedBuffer{limit: maxOutBytes}
	stderrBuf := &cappedBuffer{limit: 64 * 1024}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	err := cmd.Run()
	outStr := stdoutBuf.String()
	if err != nil {
		errMsg := strings.TrimSpace(stderrBuf.String())
		if errMsg == "" {
			errMsg = strings.TrimSpace(outStr)
		}
		if errMsg == "" {
			errMsg = err.Error()
		}
		return outStr, stdoutBuf.truncated, fmt.Errorf("git %s: %s", strings.Join(args, " "), errMsg)
	}
	return outStr, stdoutBuf.truncated, nil
}

func runGitWithTimeout(dir string, timeout time.Duration, args ...string) (string, error) {
	out, _, err := runGitBounded(context.Background(), dir, timeout, maxGitStdOutputBytes, args...)
	return out, err
}

func runGit(dir string, args ...string) (string, error) {
	return runGitWithTimeout(dir, 10*time.Second, args...)
}

func runGitCtx(ctx context.Context, dir string, maxBytes int, args ...string) (string, bool, error) {
	return runGitBounded(ctx, dir, 10*time.Second, maxBytes, args...)
}

func runGitNetwork(dir string, args ...string) (string, error) {
	out, errOut, err := func() (string, string, error) {
		initGitMetaOnce()
		gitBin := cachedGitBin
		if gitBin == "" {
			var lookErr error
			gitBin, lookErr = exec.LookPath("git")
			if lookErr != nil {
				return "", "", fmt.Errorf("システムに Git がインストールされていません")
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		select {
		case gitProcSem <- struct{}{}:
			defer func() { <-gitProcSem }()
		case <-ctx.Done():
			return "", "", ctx.Err()
		}

		fullArgs := append([]string{
			"-c", "core.quotepath=false",
			"-c", "i18n.logOutputEncoding=utf-8",
			"-c", "gc.auto=0",
		}, args...)
		cmd := procutil.CommandContext(ctx, gitBin, fullArgs...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader("")
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C.UTF-8")

		stdoutBuf := &cappedBuffer{limit: 256 * 1024}
		stderrBuf := &cappedBuffer{limit: 256 * 1024}
		cmd.Stdout = stdoutBuf
		cmd.Stderr = stderrBuf
		runErr := cmd.Run()
		return stdoutBuf.String(), stderrBuf.String(), runErr
	}()
	combined := strings.TrimSpace(out + "\n" + errOut)
	if err != nil {
		if combined == "" {
			combined = err.Error()
		}
		return combined, fmt.Errorf("git %s: %s", strings.Join(args, " "), combined)
	}
	return combined, nil
}

func rejectLeadingDash(label, val string) error {
	v := strings.TrimSpace(val)
	if v == "" {
		return fmt.Errorf("%s を入力してください", label)
	}
	if strings.HasPrefix(v, "-") {
		return fmt.Errorf("不正な %s です ('-' で始まる名前は指定できません): %s", label, v)
	}
	return nil
}

func findGitRootFast(startDir string) (repoRoot, gitDir string, ok bool) {
	cur := filepath.Clean(startDir)
	for {
		dotGit := filepath.Join(cur, ".git")
		if info, err := os.Stat(dotGit); err == nil {
			if info.IsDir() {
				return cur, dotGit, true
			}
			return cur, resolveDotGitDir(cur), true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", "", false
		}
		cur = parent
	}
}

// GetGitStatus returns full Git state for the workspace directory with short-TTL coalescing,
// bounded subprocess concurrency, and safe untracked-directory handling.
func (m *Manager) GetGitStatus() GitStatus {
	return m.GetGitStatusContext(context.Background())
}

// GetGitStatusContext returns full Git state honoring ctx cancellation.
func (m *Manager) GetGitStatusContext(ctx context.Context) GitStatus {
	st := GitStatus{
		Branches:       []string{},
		BranchDetails:  []GitBranchInfo{},
		RemoteBranches: []GitBranchInfo{},
		Remotes:        []GitRemoteInfo{},
		Stashes:        []GitStashEntry{},
		Tags:           []GitTagInfo{},
		Changes:        []GitChange{},
		RecentCommits:  []GitCommit{},
		FileStatusMap:  map[string]string{},
		Repo: GitRepoInfo{
			Name:    filepath.Base(m.RootDir),
			RootDir: m.RootDir,
		},
	}
	initGitMetaOnce()
	if cachedGitBin == "" {
		if _, err := exec.LookPath("git"); err != nil {
			return st
		}
	}
	st.Available = true
	st.GitVersion = cachedGitVer

	repoRoot, gitDir, isRepo := findGitRootFast(m.RootDir)
	if !isRepo {
		return st
	}
	cleanRepoRoot := filepath.Clean(repoRoot)

	// Return coalesced recent snapshot if queried multiple times within 350ms
	gitStatusFlightMu.Lock()
	if snap, ok := gitStatusSnapshots[cleanRepoRoot]; ok && time.Since(snap.at) < gitStatusCoalesceWindow {
		cached := snap.status
		gitStatusFlightMu.Unlock()
		return cached
	}
	gitStatusFlightMu.Unlock()

	st.IsRepo = true
	st.Repo.RootDir = repoRoot
	st.Repo.Name = filepath.Base(repoRoot)

	// Detect merge / rebase state directly via filesystem stat (<0.02ms)
	if _, err := os.Stat(filepath.Join(gitDir, "MERGE_HEAD")); err == nil {
		st.Repo.StateBanner = "MERGING (マージ進行中)"
	} else if _, err := os.Stat(filepath.Join(gitDir, "rebase-merge")); err == nil {
		st.Repo.StateBanner = "REBASING (リベース進行中)"
	} else if _, err := os.Stat(filepath.Join(gitDir, "rebase-apply")); err == nil {
		st.Repo.StateBanner = "REBASING (リベース進行中)"
	}

	// Read remotes & user.name/user.email directly from .git/config in pure Go (<0.05ms, zero subprocesses)
	if remotes, uName, uEmail, ok := parseDotGitConfigFast(gitDir); ok {
		st.Remotes = remotes
		st.Repo.UserName = uName
		st.Repo.UserEmail = uEmail
	} else {
		st.Remotes = m.listRemotesInternal()
	}

	// Use `-u` (`-unormal`) rather than `-uall` so untracked huge folders (e.g. node_modules) never enumerate 50,000 files!
	const sep = "\x1f"
	refFmt := "%(refname)" + sep + "%(HEAD)" + sep + "%(upstream:short)" + sep + "%(upstream:track,nobracket)" + sep + "%(objectname:short)" + sep + "%(creatordate:relative)" + sep + "%(contents:subject)"

	var statusRaw, refsRaw string
	var statusErr, refsErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		statusRaw, _, statusErr = runGitCtx(ctx, m.RootDir, maxGitStdOutputBytes, "status", "--porcelain=v2", "--branch", "-u")
	}()
	go func() {
		defer wg.Done()
		refsRaw, _, refsErr = runGitCtx(ctx, m.RootDir, maxGitStdOutputBytes, "for-each-ref", "--sort=-committerdate", "--format="+refFmt, "refs/heads", "refs/remotes", "refs/tags")
	}()
	wg.Wait()

	appendChangeBounded := func(ch GitChange, mapStatus string) {
		st.TotalChanges++
		if len(st.FileStatusMap) < 1500 {
			st.FileStatusMap[ch.Path] = mapStatus
		}
		if len(st.Changes) < maxGitStatusChanges {
			st.Changes = append(st.Changes, ch)
		} else {
			st.ChangesTruncated = true
		}
	}

	if statusErr == nil {
		for _, line := range strings.Split(statusRaw, "\n") {
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "# ") {
				switch {
				case strings.HasPrefix(line, "# branch.oid "):
					oid := strings.TrimSpace(strings.TrimPrefix(line, "# branch.oid "))
					if oid != "" && oid != "(initial)" {
						st.Repo.HeadFullHash = oid
						if len(oid) >= 7 {
							st.Repo.HeadHash = oid[:7]
						} else {
							st.Repo.HeadHash = oid
						}
					}
				case strings.HasPrefix(line, "# branch.head "):
					hd := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head "))
					if hd != "" && hd != "(detached)" {
						st.Branch = hd
					}
				case strings.HasPrefix(line, "# branch.upstream "):
					st.Repo.Upstream = strings.TrimSpace(strings.TrimPrefix(line, "# branch.upstream "))
				case strings.HasPrefix(line, "# branch.ab "):
					ab := strings.Fields(strings.TrimPrefix(line, "# branch.ab "))
					if len(ab) >= 2 {
						st.Repo.Ahead, _ = strconv.Atoi(strings.TrimPrefix(ab[0], "+"))
						st.Repo.Behind, _ = strconv.Atoi(strings.TrimPrefix(ab[1], "-"))
					}
				}
				continue
			}
			if strings.HasPrefix(line, "? ") {
				p := strings.TrimSuffix(filepath.ToSlash(strings.Trim(strings.TrimSpace(line[2:]), `"`)), "/")
				appendChangeBounded(GitChange{Path: p, Status: "U", Staged: false}, "U")
				continue
			}
			if strings.HasPrefix(line, "u ") {
				fields := strings.SplitN(line, " ", 11)
				if len(fields) >= 11 {
					p := filepath.ToSlash(strings.Trim(fields[10], `"`))
					appendChangeBounded(GitChange{Path: p, Status: "C", Staged: false}, "C")
				}
				continue
			}
			if strings.HasPrefix(line, "1 ") {
				fields := strings.SplitN(line, " ", 9)
				if len(fields) >= 9 && len(fields[1]) >= 2 {
					xy := fields[1]
					p := filepath.ToSlash(strings.Trim(fields[8], `"`))
					x, y := xy[0], xy[1]
					if x != '.' && x != ' ' && x != '?' {
						appendChangeBounded(GitChange{Path: p, Status: string(x), Staged: true}, string(x))
					}
					if y != '.' && y != ' ' && y != '?' {
						appendChangeBounded(GitChange{Path: p, Status: string(y), Staged: false}, string(y))
					}
				}
				continue
			}
			if strings.HasPrefix(line, "2 ") {
				fields := strings.SplitN(line, " ", 10)
				if len(fields) >= 10 && len(fields[1]) >= 2 {
					xy := fields[1]
					pathPair := strings.SplitN(fields[9], "\t", 2)
					p := filepath.ToSlash(strings.Trim(pathPair[0], `"`))
					oldP := ""
					if len(pathPair) == 2 {
						oldP = filepath.ToSlash(strings.Trim(pathPair[1], `"`))
					}
					x, y := xy[0], xy[1]
					if x != '.' && x != ' ' && x != '?' {
						appendChangeBounded(GitChange{Path: p, OldPath: oldP, Status: string(x), Staged: true}, string(x))
					}
					if y != '.' && y != ' ' && y != '?' {
						appendChangeBounded(GitChange{Path: p, OldPath: oldP, Status: string(y), Staged: false}, string(y))
					}
				}
				continue
			}
		}
	}

	if st.Branch == "" {
		if st.Repo.HeadHash != "" {
			st.Branch = "HEAD (" + st.Repo.HeadHash + ")"
		} else {
			st.Branch = "main"
		}
	}

	if refsErr == nil {
		for _, line := range strings.Split(strings.TrimSpace(refsRaw), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.SplitN(line, sep, 7)
			if len(parts) < 7 {
				continue
			}
			fullRef := strings.TrimSpace(parts[0])
			switch {
			case strings.HasPrefix(fullRef, "refs/heads/"):
				name := strings.TrimPrefix(fullRef, "refs/heads/")
				if name == "" {
					continue
				}
				st.Branches = append(st.Branches, name)
				st.BranchDetails = append(st.BranchDetails, GitBranchInfo{
					Name:       name,
					IsCurrent:  strings.TrimSpace(parts[1]) == "*",
					IsRemote:   false,
					Upstream:   strings.TrimSpace(parts[2]),
					TrackInfo:  strings.TrimSpace(parts[3]),
					LastHash:   strings.TrimSpace(parts[4]),
					LastDate:   strings.TrimSpace(parts[5]),
					LastCommit: strings.TrimSpace(parts[6]),
				})
			case strings.HasPrefix(fullRef, "refs/remotes/"):
				name := strings.TrimPrefix(fullRef, "refs/remotes/")
				if name == "" || strings.HasSuffix(name, "/HEAD") || !strings.Contains(name, "/") {
					continue
				}
				st.RemoteBranches = append(st.RemoteBranches, GitBranchInfo{
					Name:       name,
					IsRemote:   true,
					LastHash:   strings.TrimSpace(parts[4]),
					LastDate:   strings.TrimSpace(parts[5]),
					LastCommit: strings.TrimSpace(parts[6]),
				})
			case strings.HasPrefix(fullRef, "refs/tags/"):
				name := strings.TrimPrefix(fullRef, "refs/tags/")
				if name == "" {
					continue
				}
				st.Tags = append(st.Tags, GitTagInfo{
					Name:    name,
					Hash:    strings.TrimSpace(parts[4]),
					Date:    strings.TrimSpace(parts[5]),
					Subject: strings.TrimSpace(parts[6]),
				})
			}
		}
	}

	stashKey := "none"
	if _, err := os.Stat(filepath.Join(gitDir, "refs", "stash")); err == nil {
		if lInfo, lErr := os.Stat(filepath.Join(gitDir, "logs", "refs", "stash")); lErr == nil {
			stashKey = fmt.Sprintf("%d:%d", lInfo.Size(), lInfo.ModTime().UnixNano())
		} else {
			stashKey = "present"
		}
	}

	gitRepoCacheMu.RLock()
	memo := gitRepoCaches[cleanRepoRoot]
	gitRepoCacheMu.RUnlock()

	if stashKey == "none" {
		st.Stashes = []GitStashEntry{}
	} else if memo != nil && memo.stashStatKey == stashKey {
		st.Stashes = memo.stashes
	} else {
		st.Stashes = m.listStashesInternal()
	}

	if st.Repo.HeadFullHash == "" {
		st.Repo.TotalCommits = 0
		st.RecentCommits = []GitCommit{}
	} else if memo != nil && memo.headFullHash == st.Repo.HeadFullHash && memo.refsDigest == refsRaw {
		st.Repo.TotalCommits = memo.totalCommits
		st.RecentCommits = memo.recentCommits
	} else {
		var cnt int
		var commits []GitCommit
		if cntRaw, _, err := runGitCtx(ctx, m.RootDir, 4096, "rev-list", "--count", "HEAD"); err == nil {
			cnt, _ = strconv.Atoi(strings.TrimSpace(cntRaw))
		}
		if cm, err := m.GitLogContext(ctx, "--all", "", 60); err == nil && cm != nil {
			commits = cm
		} else {
			commits = []GitCommit{}
		}
		st.Repo.TotalCommits = cnt
		st.RecentCommits = commits

		gitRepoCacheMu.Lock()
		gitRepoCaches[cleanRepoRoot] = &repoGitMemo{
			headFullHash:  st.Repo.HeadFullHash,
			refsDigest:    refsRaw,
			totalCommits:  cnt,
			recentCommits: commits,
			stashStatKey:  stashKey,
			stashes:       st.Stashes,
		}
		gitRepoCacheMu.Unlock()
	}

	if memo != nil && memo.stashStatKey != stashKey {
		gitRepoCacheMu.Lock()
		if cur, ok := gitRepoCaches[cleanRepoRoot]; ok {
			cur.stashStatKey = stashKey
			cur.stashes = st.Stashes
		}
		gitRepoCacheMu.Unlock()
	}

	if ctx == nil || ctx.Err() == nil {
		gitStatusFlightMu.Lock()
		gitStatusSnapshots[cleanRepoRoot] = cachedStatusSnap{at: time.Now(), status: st}
		gitStatusFlightMu.Unlock()
	}

	return st
}

func (m *Manager) listRemotesInternal() []GitRemoteInfo {
	raw, err := runGit(m.RootDir, "remote", "-v")
	if err != nil || strings.TrimSpace(raw) == "" {
		return []GitRemoteInfo{}
	}
	byName := map[string]*GitRemoteInfo{}
	var order []string
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[0]
		url := fields[1]
		kind := ""
		if len(fields) >= 3 {
			kind = strings.Trim(fields[2], "()")
		}
		rm, exists := byName[name]
		if !exists {
			rm = &GitRemoteInfo{Name: name, FetchURL: url, PushURL: url}
			byName[name] = rm
			order = append(order, name)
		}
		if kind == "fetch" {
			rm.FetchURL = url
		} else if kind == "push" {
			rm.PushURL = url
		}
	}
	out := make([]GitRemoteInfo, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out
}

func (m *Manager) listStashesInternal() []GitStashEntry {
	const sep = "\x1f"
	raw, err := runGit(m.RootDir, "stash", "list", "--pretty=format:%gd"+sep+"%cr"+sep+"%gs")
	if err != nil || strings.TrimSpace(raw) == "" {
		return []GitStashEntry{}
	}
	out := []GitStashEntry{}
	for idx, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, sep, 3)
		if len(parts) < 3 {
			continue
		}
		ref := strings.TrimSpace(parts[0])
		date := strings.TrimSpace(parts[1])
		msg := strings.TrimSpace(parts[2])
		branch := ""
		if strings.HasPrefix(msg, "WIP on ") || strings.HasPrefix(msg, "On ") {
			if colon := strings.Index(msg, ":"); colon > 0 {
				prefix := strings.TrimPrefix(strings.TrimPrefix(msg[:colon], "WIP on "), "On ")
				branch = strings.TrimSpace(prefix)
				msg = strings.TrimSpace(msg[colon+1:])
			}
		}
		out = append(out, GitStashEntry{
			Ref:     ref,
			Index:   idx,
			Branch:  branch,
			Message: msg,
			Date:    date,
		})
	}
	return out
}

// parseGitShortStat extracts (filesChanged, additions, deletions) from a `git log --shortstat` summary line.
func parseGitShortStat(line string) (files, add, del int, ok bool) {
	s := strings.TrimSpace(line)
	if !strings.Contains(s, "file") || !strings.Contains(s, "changed") {
		return 0, 0, 0, false
	}
	for _, seg := range strings.Split(s, ",") {
		seg = strings.TrimSpace(seg)
		fields := strings.Fields(seg)
		if len(fields) < 2 {
			continue
		}
		n, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		switch {
		case strings.HasPrefix(fields[1], "file"):
			files = n
			ok = true
		case strings.HasPrefix(fields[1], "insertion"):
			add = n
			ok = true
		case strings.HasPrefix(fields[1], "deletion"):
			del = n
			ok = true
		}
	}
	return files, add, del, ok
}

// GitLog retrieves commit history entries filtered by branch/ref and optional search query.
func (m *Manager) GitLog(ref, search string, limit int) ([]GitCommit, error) {
	return m.GitLogContext(context.Background(), ref, search, limit)
}

// GitLogContext retrieves commit history honoring ctx cancellation, `--ignore-missing` broken-ref resilience,
// and `core.bigFileThreshold=2m` + `--no-renames` so large binaries are never decompressed.
func (m *Manager) GitLogContext(ctx context.Context, ref, search string, limit int) ([]GitCommit, error) {
	if limit <= 0 {
		limit = 60
	}
	if limit > 150 {
		limit = 150
	}
	const sep = "\x1f"
	const recPrefix = "__GLEAM_COMMIT__" + sep
	format := recPrefix + "%h" + sep + "%H" + sep + "%p" + sep + "%an" + sep + "%ae" + sep + "%ar" + sep + "%ai" + sep + "%D" + sep + "%s"
	baseArgs := []string{"log", fmt.Sprintf("-n%d", limit), "--ignore-missing", "--topo-order", "--no-renames", "--shortstat", "--pretty=format:" + format}

	ref = strings.TrimSpace(ref)
	args := append([]string{}, baseArgs...)
	if ref == "--all" || ref == "all" || ref == "" {
		args = append(args, "--all")
	} else {
		if err := rejectLeadingDash("ブランチ / Ref", ref); err != nil {
			return nil, err
		}
		args = append(args, ref)
	}
	search = strings.TrimSpace(search)
	if search != "" {
		args = append(args, "--fixed-strings", "-i", "--grep="+search)
	}

	raw, _, err := runGitCtx(ctx, m.RootDir, maxGitStdOutputBytes, args...)
	if err != nil {
		errText := err.Error()
		if strings.Contains(errText, "does not have any commits") || strings.Contains(errText, "bad default revision") {
			return []GitCommit{}, nil
		}
		// Fallback to HEAD if `--all` encountered a corrupted ref in .git/refs/remotes after an OS crash
		if ref == "--all" || ref == "all" || ref == "" {
			fbArgs := append([]string{}, baseArgs...)
			fbArgs = append(fbArgs, "HEAD")
			if search != "" {
				fbArgs = append(fbArgs, "--fixed-strings", "-i", "--grep="+search)
			}
			raw, _, err = runGitCtx(ctx, m.RootDir, maxGitStdOutputBytes, fbArgs...)
		}
		if err != nil {
			if strings.Contains(err.Error(), "does not have any commits") || strings.Contains(err.Error(), "bad default revision") {
				return []GitCommit{}, nil
			}
			return nil, err
		}
	}

	commits := []GitCommit{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, recPrefix) {
			payload := strings.TrimPrefix(trimmed, recPrefix)
			parts := strings.SplitN(payload, sep, 9)
			if len(parts) < 9 {
				continue
			}
			var parents []string
			if pStr := strings.TrimSpace(parts[2]); pStr != "" {
				parents = strings.Fields(pStr)
			}
			var refs []string
			if rStr := strings.TrimSpace(parts[7]); rStr != "" {
				for _, r := range strings.Split(rStr, ",") {
					rt := strings.TrimSpace(r)
					if rt != "" {
						refs = append(refs, rt)
					}
				}
			}
			iso := strings.TrimSpace(parts[6])
			shortDate := ""
			if len(iso) >= 16 {
				shortDate = strings.ReplaceAll(iso[:16], "-", "/")
			}
			commits = append(commits, GitCommit{
				Hash:      strings.TrimSpace(parts[0]),
				FullHash:  strings.TrimSpace(parts[1]),
				Parents:   parents,
				Author:    strings.TrimSpace(parts[3]),
				Email:     strings.TrimSpace(parts[4]),
				Date:      strings.TrimSpace(parts[5]),
				ShortDate: shortDate,
				ISO:       iso,
				Refs:      refs,
				Subject:   strings.TrimSpace(parts[8]),
			})
			continue
		}
		if len(commits) > 0 {
			if f, a, d, ok := parseGitShortStat(trimmed); ok {
				last := &commits[len(commits)-1]
				last.FilesChanged = f
				last.Additions = a
				last.Deletions = d
			}
		}
	}
	return commits, nil
}

// GitShowCommitSummary inspects a commit's metadata and changed file list in ONE single git.exe process
// (zero patch dump, zero binary blob decompression), suitable for instant commit clicking in the UI.
func (m *Manager) GitShowCommitSummary(ctx context.Context, commitRef string) (*GitCommitDetail, error) {
	if err := rejectLeadingDash("コミットハッシュ", commitRef); err != nil {
		return nil, err
	}
	trimmedRef := strings.TrimSpace(commitRef)
	memoKey := filepath.Clean(m.RootDir) + "\x00" + strings.ToLower(trimmedRef)
	if is40HexSHA(trimmedRef) {
		gitRepoCacheMu.RLock()
		cached := gitShowSummaryCache[memoKey]
		gitRepoCacheMu.RUnlock()
		if cached != nil {
			return cached, nil
		}
	}

	const sep = "\x1f"
	const endBodyMarker = "\x1e__GLEAM_END_META__"
	metaFmt := "%h" + sep + "%H" + sep + "%p" + sep + "%an" + sep + "%ae" + sep + "%ar" + sep + "%ai" + sep + "%D" + sep + "%s" + sep + "%b" + endBodyMarker

	rawOut, _, err := runGitCtx(
		ctx,
		m.RootDir,
		maxGitStdOutputBytes,
		"show",
		"--raw",
		"--numstat",
		"--root",
		"--no-renames",
		"--format="+metaFmt,
		trimmedRef,
	)
	if err != nil {
		return nil, err
	}

	markerIdx := strings.Index(rawOut, endBodyMarker)
	if markerIdx < 0 {
		return nil, fmt.Errorf("failed to parse commit metadata for %s", commitRef)
	}
	metaPart := rawOut[:markerIdx]
	statPart := rawOut[markerIdx+len(endBodyMarker):]

	parts := strings.SplitN(strings.TrimLeft(metaPart, "\n"), sep, 10)
	if len(parts) < 10 {
		return nil, fmt.Errorf("incomplete commit metadata for %s", commitRef)
	}

	detail := &GitCommitDetail{
		Hash:        strings.TrimSpace(parts[0]),
		FullHash:    strings.TrimSpace(parts[1]),
		Author:      strings.TrimSpace(parts[3]),
		Email:       strings.TrimSpace(parts[4]),
		Date:        strings.TrimSpace(parts[5]),
		ISO:         strings.TrimSpace(parts[6]),
		Subject:     strings.TrimSpace(parts[8]),
		Body:        strings.TrimSpace(parts[9]),
		SummaryOnly: true,
		Files:       []GitCommitFileStat{},
	}
	if pStr := strings.TrimSpace(parts[2]); pStr != "" {
		detail.Parents = strings.Fields(pStr)
	}
	if rStr := strings.TrimSpace(parts[7]); rStr != "" {
		for _, r := range strings.Split(rStr, ",") {
			if rt := strings.TrimSpace(r); rt != "" {
				detail.Refs = append(detail.Refs, rt)
			}
		}
	}

	statusByPath := map[string]string{}
	oldByPath := map[string]string{}
	type numInfo struct {
		add    int
		del    int
		binary bool
	}
	numsByPath := map[string]numInfo{}
	var fileOrder []string

	for _, line := range strings.Split(statPart, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// `--raw` line starts with ':' e.g. `:100644 100644 a1b2c3d e4f5g6h M\tsrc/foo.gleam`
		if strings.HasPrefix(line, ":") {
			tabIdx := strings.IndexByte(line, '\t')
			if tabIdx <= 0 {
				continue
			}
			leftFields := strings.Fields(line[:tabIdx])
			if len(leftFields) < 5 {
				continue
			}
			stTok := leftFields[len(leftFields)-1]
			stLetter := stTok[:1]
			pathCols := strings.Split(line[tabIdx+1:], "\t")
			if stLetter == "R" && len(pathCols) >= 2 {
				oldP := filepath.ToSlash(strings.Trim(pathCols[0], `"`))
				newP := filepath.ToSlash(strings.Trim(pathCols[1], `"`))
				statusByPath[newP] = "R"
				oldByPath[newP] = oldP
				fileOrder = append(fileOrder, newP)
			} else if len(pathCols) >= 1 {
				p := filepath.ToSlash(strings.Trim(pathCols[0], `"`))
				statusByPath[p] = stLetter
				fileOrder = append(fileOrder, p)
			}
			continue
		}

		// `--numstat` line: `<add>\t<del>\t<path>`
		cols := strings.SplitN(line, "\t", 3)
		if len(cols) < 3 {
			continue
		}
		p := normalizeRenameNumstatPath(filepath.ToSlash(strings.Trim(cols[2], `"`)))
		ni := numInfo{}
		if cols[0] == "-" || cols[1] == "-" || isNonDiffableBinaryPath(p) {
			ni.binary = true
		} else {
			ni.add, _ = strconv.Atoi(cols[0])
			ni.del, _ = strconv.Atoi(cols[1])
			detail.TotalAdditions += ni.add
			detail.TotalDeletions += ni.del
		}
		numsByPath[p] = ni
		if _, had := statusByPath[p]; !had {
			fileOrder = append(fileOrder, p)
		}
	}

	seen := map[string]bool{}
	for _, p := range fileOrder {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		stLetter := statusByPath[p]
		if stLetter == "" {
			stLetter = "M"
		}
		ni := numsByPath[p]
		isBin := ni.binary || isNonDiffableBinaryPath(p)
		detail.Files = append(detail.Files, GitCommitFileStat{
			Path:      p,
			OldPath:   oldByPath[p],
			Status:    stLetter,
			Additions: ni.add,
			Deletions: ni.del,
			Binary:    isBin,
		})
	}

	if detail.FullHash != "" {
		fullKey := filepath.Clean(m.RootDir) + "\x00" + strings.ToLower(detail.FullHash)
		gitRepoCacheMu.Lock()
		if len(gitShowSummaryCache) >= 64 {
			gitShowSummaryCache = map[string]*GitCommitDetail{}
		}
		gitShowSummaryCache[fullKey] = detail
		gitRepoCacheMu.Unlock()
	}

	return detail, nil
}

// GitShowCommit returns commit metadata + changed files, attaching inline patches ONLY for compact commits
// (<= 12 files and <= 1,200 changed lines, skipping all binaries) so large commits never trigger memory spikes.
func (m *Manager) GitShowCommit(commitRef string) (*GitCommitDetail, error) {
	return m.GitShowCommitContext(context.Background(), commitRef, false)
}

// GitShowCommitContext inspects a commit with optional summaryOnly mode (used by the fast VS Code UI).
func (m *Manager) GitShowCommitContext(ctx context.Context, commitRef string, summaryOnly bool) (*GitCommitDetail, error) {
	summary, err := m.GitShowCommitSummary(ctx, commitRef)
	if err != nil {
		return nil, err
	}
	if summaryOnly {
		return summary, nil
	}

	fullKey := filepath.Clean(m.RootDir) + "\x00" + strings.ToLower(summary.FullHash)
	if summary.FullHash != "" {
		gitRepoCacheMu.RLock()
		cachedFull := gitShowFullCache[fullKey]
		gitRepoCacheMu.RUnlock()
		if cachedFull != nil {
			return cachedFull, nil
		}
	}

	// Copy summary so we never mutate the cached summary entry
	cloneFiles := make([]GitCommitFileStat, len(summary.Files))
	copy(cloneFiles, summary.Files)
	out := *summary
	out.SummaryOnly = false
	out.Files = cloneFiles

	// Safety guard: only populate inline multi-file patches automatically when the commit is small!
	if len(out.Files) > 0 && len(out.Files) <= 12 && (out.TotalAdditions+out.TotalDeletions) <= 1200 {
		patchRaw, _, patchErr := runGitCtx(
			ctx,
			m.RootDir,
			maxGitSingleDiffBytes,
			"show",
			"--format=",
			"--unified=3",
			"--root",
			"--no-renames",
			"--no-ext-diff",
			"--no-textconv",
			summary.FullHash,
		)
		if patchErr == nil && patchRaw != "" {
			patchByPath := splitUnifiedDiffByFile(patchRaw)
			for i := range out.Files {
				if out.Files[i].Binary {
					continue
				}
				if p, ok := patchByPath[out.Files[i].Path]; ok {
					capped, trunc := capUnifiedDiffLines(p, maxGitSingleDiffLines)
					out.Files[i].Patch = capped
					out.Files[i].Truncated = trunc
				}
			}
		}
	}

	if out.FullHash != "" {
		gitRepoCacheMu.Lock()
		if len(gitShowFullCache) >= 24 {
			gitShowFullCache = map[string]*GitCommitDetail{}
		}
		gitShowFullCache[fullKey] = &out
		gitRepoCacheMu.Unlock()
	}

	return &out, nil
}

// GitCommitFileDiff fetches the bounded unified diff for a SINGLE file in a specific commit on demand (< 10ms).
func (m *Manager) GitCommitFileDiff(ctx context.Context, commitRef, relPath string) (GitFileDiffResult, error) {
	if err := rejectLeadingDash("コミットハッシュ", commitRef); err != nil {
		return GitFileDiffResult{}, err
	}
	cleanPath := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "/")
	if cleanPath == "" {
		return GitFileDiffResult{}, fmt.Errorf("file path is required")
	}
	res := GitFileDiffResult{
		Hash: strings.TrimSpace(commitRef),
		Path: cleanPath,
	}
	if isNonDiffableBinaryPath(cleanPath) {
		res.Binary = true
		return res, nil
	}

	raw, byteTrunc, err := runGitCtx(
		ctx,
		m.RootDir,
		maxGitSingleDiffBytes,
		"show",
		"--format=",
		"--unified=3",
		"--root",
		"--no-renames",
		"--no-ext-diff",
		"--no-textconv",
		res.Hash,
		"--",
		cleanPath,
	)
	if err != nil {
		return res, err
	}
	if strings.Contains(raw, "Binary files ") || strings.Contains(raw, "GIT binary patch") {
		res.Binary = true
		res.Diff = ""
		return res, nil
	}
	capped, lineTrunc := capUnifiedDiffLines(raw, maxGitSingleDiffLines)
	res.Diff = capped
	res.Truncated = byteTrunc || lineTrunc
	return res, nil
}

// GitFileAtCommit returns a bounded text preview of a file as it existed at a given commit ref,
// safely rejecting binary files (.exe, .dll, images, PDFs, etc.) without reading multi-MB blobs.
func (m *Manager) GitFileAtCommit(commitRef, relPath string) (string, error) {
	return m.GitFileAtCommitContext(context.Background(), commitRef, relPath)
}

// GitFileAtCommitContext returns a bounded text preview of a historical file honoring ctx cancellation.
func (m *Manager) GitFileAtCommitContext(ctx context.Context, commitRef, relPath string) (string, error) {
	if err := rejectLeadingDash("コミット", commitRef); err != nil {
		return "", err
	}
	cleanPath := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "/")
	if isNonDiffableBinaryPath(cleanPath) {
		return "", fmt.Errorf("バイナリファイル (%s) はテキスト全文表示の対象外です", cleanPath)
	}
	raw, truncated, err := runGitCtx(ctx, m.RootDir, maxGitSnapshotBytes, "show", strings.TrimSpace(commitRef)+":"+cleanPath)
	if err != nil {
		return "", err
	}
	sample := []byte(raw)
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if isBinaryBuffer(sample) {
		return "", fmt.Errorf("バイナリファイル (%s) はテキスト全文表示の対象外です", cleanPath)
	}
	if truncated {
		raw += "\n\n// ... (高速・省メモリ保護のため先頭 256 KB のみ表示しています)"
	}
	return raw, nil
}

func normalizeRenameNumstatPath(raw string) string {
	if lb, rb := strings.Index(raw, "{"), strings.Index(raw, "}"); lb >= 0 && rb > lb {
		inner := raw[lb+1 : rb]
		if arrow := strings.Index(inner, " => "); arrow >= 0 {
			newPart := inner[arrow+4:]
			return filepath.ToSlash(filepath.Clean(raw[:lb] + newPart + raw[rb+1:]))
		}
	}
	if arrow := strings.Index(raw, " => "); arrow >= 0 {
		return strings.TrimSpace(raw[arrow+4:])
	}
	return strings.TrimSpace(raw)
}

func splitUnifiedDiffByFile(fullDiff string) map[string]string {
	res := map[string]string{}
	chunks := strings.Split(fullDiff, "diff --git ")
	for _, ch := range chunks {
		if strings.TrimSpace(ch) == "" {
			continue
		}
		block := "diff --git " + strings.TrimRight(ch, "\n")
		firstNL := strings.IndexByte(ch, '\n')
		header := ch
		if firstNL >= 0 {
			header = ch[:firstNL]
		}
		filePath := ""
		for _, line := range strings.Split(block, "\n") {
			if strings.HasPrefix(line, "+++ b/") {
				filePath = strings.TrimPrefix(line, "+++ b/")
				break
			}
		}
		if filePath == "" {
			if idx := strings.Index(header, " b/"); idx >= 0 {
				filePath = strings.TrimSpace(header[idx+3:])
			} else if idx := strings.Index(header, "a/"); idx >= 0 {
				rest := header[idx+2:]
				if sp := strings.IndexByte(rest, ' '); sp > 0 {
					filePath = rest[:sp]
				}
			}
		}
		filePath = strings.Trim(filePath, `"`)
		if filePath != "" {
			res[filePath] = block
		}
	}
	return res
}

// GitInit initializes a new Git repository in RootDir.
func (m *Manager) GitInit(defaultBranch string) error {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer invalidateGitShowMemoForDir(m.RootDir)

	if defaultBranch != "" {
		if err := rejectLeadingDash("初期ブランチ名", defaultBranch); err != nil {
			return err
		}
		if _, err := runGit(m.RootDir, "init", "-b", defaultBranch); err == nil {
			return nil
		}
	}
	_, err := runGit(m.RootDir, "init")
	return err
}

// GitSetUserConfig sets local repository user.name and user.email.
func (m *Manager) GitSetUserConfig(name, email string) error {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer m.InvalidateGitStatusCache()

	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name != "" {
		if _, err := runGit(m.RootDir, "config", "user.name", name); err != nil {
			return err
		}
	}
	if email != "" {
		if _, err := runGit(m.RootDir, "config", "user.email", email); err != nil {
			return err
		}
	}
	return nil
}

// GitClone clones repoURL into destDir and returns the cloned directory path.
func GitClone(repoURL, destDir string) (string, error) {
	if err := rejectLeadingDash("リポジトリ URL", repoURL); err != nil {
		return "", err
	}
	absDest, err := filepath.Abs(strings.TrimSpace(destDir))
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(absDest)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return "", err
	}
	out, err := runGitNetwork(parent, "clone", repoURL, absDest)
	if err != nil {
		return out, err
	}
	return absDest, nil
}

func (m *Manager) GitStage(relPath string, stageAll bool) error {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer m.InvalidateGitStatusCache()

	if stageAll {
		_, err := runGit(m.RootDir, "add", "-A")
		return err
	}
	_, err := runGit(m.RootDir, "add", "--", relPath)
	return err
}

func (m *Manager) GitUnstage(relPath string, unstageAll bool) error {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer m.InvalidateGitStatusCache()

	if unstageAll {
		_, err := runGit(m.RootDir, "reset", "HEAD")
		return err
	}
	_, err := runGit(m.RootDir, "reset", "HEAD", "--", relPath)
	return err
}

func (m *Manager) GitDiscard(relPath string, untracked bool) error {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer m.InvalidateGitStatusCache()

	if strings.TrimSpace(relPath) == "" {
		return fmt.Errorf("file path is required")
	}
	if untracked {
		full, err := m.SafePath(relPath)
		if err != nil {
			return err
		}
		return os.RemoveAll(full)
	}
	_, err := runGit(m.RootDir, "checkout", "--", relPath)
	return err
}

// GitDiff returns a safe, binary-aware, size-capped working tree or staged diff for relPath.
func (m *Manager) GitDiff(relPath string, staged bool) (string, error) {
	res, err := m.GitDiffContext(context.Background(), relPath, staged)
	return res.Diff, err
}

// GitDiffContext returns a bounded working tree or staged diff honoring ctx cancellation.
func (m *Manager) GitDiffContext(ctx context.Context, relPath string, staged bool) (GitFileDiffResult, error) {
	cleanPath := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(relPath)), "/")
	res := GitFileDiffResult{Path: cleanPath}

	if cleanPath != "" && isNonDiffableBinaryPath(cleanPath) {
		res.Binary = true
		res.Diff = fmt.Sprintf("Binary files a/%s and b/%s differ\n", cleanPath, cleanPath)
		return res, nil
	}

	if cleanPath != "" && !staged {
		stRaw, _, _ := runGitCtx(ctx, m.RootDir, 4096, "status", "--porcelain=v1", "--", cleanPath)
		if strings.HasPrefix(strings.TrimSpace(stRaw), "??") {
			fullPath, err := m.SafePath(cleanPath)
			if err == nil {
				if info, stErr := os.Stat(fullPath); stErr == nil && !info.IsDir() {
					f, openErr := os.Open(fullPath)
					if openErr == nil {
						const maxUntrackedPreview = 192 * 1024
						rawBytes, _ := io.ReadAll(io.LimitReader(f, maxUntrackedPreview+1))
						_ = f.Close()

						byteTrunc := len(rawBytes) > maxUntrackedPreview
						if byteTrunc {
							rawBytes = rawBytes[:maxUntrackedPreview]
						}
						probe := rawBytes
						if len(probe) > 8192 {
							probe = probe[:8192]
						}
						if isBinaryBuffer(probe) {
							res.Binary = true
							res.Diff = fmt.Sprintf("Binary files /dev/null and b/%s differ\n", cleanPath)
							return res, nil
						}

						lines := strings.Split(strings.ReplaceAll(string(rawBytes), "\r\n", "\n"), "\n")
						lineTrunc := false
						if len(lines) > 800 {
							lines = lines[:800]
							lineTrunc = true
						}
						var sb strings.Builder
						sb.WriteString(fmt.Sprintf("diff --git a/%s b/%s\nnew file mode 100644\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", cleanPath, cleanPath, cleanPath, len(lines)))
						for _, l := range lines {
							sb.WriteString("+" + l + "\n")
						}
						if byteTrunc || lineTrunc {
							sb.WriteString("... (高速・省メモリ保護のため以降の行を省略しました)\n")
						}
						res.Diff = sb.String()
						res.Truncated = byteTrunc || lineTrunc
						return res, nil
					}
				}
			}
		}
	}

	args := []string{"diff", "--unified=3", "--no-renames", "--no-ext-diff", "--no-textconv"}
	if staged {
		args = append(args, "--cached")
	}
	if cleanPath != "" {
		args = append(args, "--", cleanPath)
	}
	raw, byteTrunc, err := runGitCtx(ctx, m.RootDir, maxGitSingleDiffBytes, args...)
	if err != nil {
		return res, err
	}
	if strings.Contains(raw, "Binary files ") || strings.Contains(raw, "GIT binary patch") {
		res.Binary = true
	}
	capped, lineTrunc := capUnifiedDiffLines(raw, maxGitSingleDiffLines)
	res.Diff = capped
	res.Truncated = byteTrunc || lineTrunc
	return res, nil
}

func (m *Manager) ensureGitAuthorLocked() {
	if repoRoot, gitDir, ok := findGitRootFast(m.RootDir); ok {
		_ = repoRoot
		if _, uName, _, cfgOk := parseDotGitConfigFast(gitDir); cfgOk && strings.TrimSpace(uName) != "" {
			return
		}
	}
	if name, err := runGit(m.RootDir, "config", "user.name"); err != nil || strings.TrimSpace(name) == "" {
		_, _ = runGit(m.RootDir, "config", "user.name", "Gleam Developer")
		_, _ = runGit(m.RootDir, "config", "user.email", "dev@gleam-studio.local")
	}
}

func (m *Manager) GitCommit(message string, amend bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	message = strings.TrimSpace(message)
	if message == "" {
		return "", fmt.Errorf("コミットメッセージを入力してください")
	}
	m.ensureGitAuthorLocked()
	defer invalidateGitShowMemoForDir(m.RootDir)
	args := []string{"commit"}
	if amend {
		args = append(args, "--amend")
	}
	args = append(args, "-m", message)
	return runGit(m.RootDir, args...)
}

func (m *Manager) GitRevertCommit(commitHash string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("コミットハッシュ", commitHash); err != nil {
		return "", err
	}
	m.ensureGitAuthorLocked()
	defer invalidateGitShowMemoForDir(m.RootDir)
	return runGit(m.RootDir, "revert", "--no-edit", commitHash)
}

func (m *Manager) GitCheckout(branch string, create bool, startPoint string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("ブランチ名", branch); err != nil {
		return "", err
	}
	defer invalidateGitShowMemoForDir(m.RootDir)
	if create {
		args := []string{"checkout", "-b", branch}
		if strings.TrimSpace(startPoint) != "" {
			if err := rejectLeadingDash("作成元", startPoint); err != nil {
				return "", err
			}
			args = append(args, strings.TrimSpace(startPoint))
		}
		return runGit(m.RootDir, args...)
	}
	if strings.Contains(branch, "/") {
		remotes := m.listRemotesInternal()
		for _, rm := range remotes {
			prefix := rm.Name + "/"
			if strings.HasPrefix(branch, prefix) {
				localName := strings.TrimPrefix(branch, prefix)
				if _, err := runGit(m.RootDir, "show-ref", "--verify", "--quiet", "refs/heads/"+localName); err != nil {
					return runGit(m.RootDir, "checkout", "--track", branch)
				}
				return runGit(m.RootDir, "checkout", localName)
			}
		}
	}
	return runGit(m.RootDir, "checkout", branch)
}

func (m *Manager) GitBranchRename(oldName, newName string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("変更前ブランチ名", oldName); err != nil {
		return "", err
	}
	if err := rejectLeadingDash("新しいブランチ名", newName); err != nil {
		return "", err
	}
	defer invalidateGitShowMemoForDir(m.RootDir)
	return runGit(m.RootDir, "branch", "-m", oldName, newName)
}

func (m *Manager) GitBranchDelete(branch string, force bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("削除するブランチ名", branch); err != nil {
		return "", err
	}
	defer invalidateGitShowMemoForDir(m.RootDir)
	flag := "-d"
	if force {
		flag = "-D"
	}
	return runGit(m.RootDir, "branch", flag, branch)
}

func (m *Manager) GitMerge(branch string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("マージ元ブランチ名", branch); err != nil {
		return "", err
	}
	m.ensureGitAuthorLocked()
	defer invalidateGitShowMemoForDir(m.RootDir)
	return runGit(m.RootDir, "merge", branch)
}

func (m *Manager) GitRemoteOp(action, name, newName, url string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer m.InvalidateGitStatusCache()

	switch action {
	case "add":
		if err := rejectLeadingDash("リモート名", name); err != nil {
			return "", err
		}
		if err := rejectLeadingDash("リモート URL", url); err != nil {
			return "", err
		}
		return runGit(m.RootDir, "remote", "add", name, url)
	case "set-url":
		if err := rejectLeadingDash("リモート名", name); err != nil {
			return "", err
		}
		if err := rejectLeadingDash("新しい URL", url); err != nil {
			return "", err
		}
		return runGit(m.RootDir, "remote", "set-url", name, url)
	case "rename":
		if err := rejectLeadingDash("リモート名", name); err != nil {
			return "", err
		}
		if err := rejectLeadingDash("新しいリモート名", newName); err != nil {
			return "", err
		}
		return runGit(m.RootDir, "remote", "rename", name, newName)
	case "remove":
		if err := rejectLeadingDash("リモート名", name); err != nil {
			return "", err
		}
		return runGit(m.RootDir, "remote", "remove", name)
	default:
		return "", fmt.Errorf("unknown remote action: %s", action)
	}
}

func (m *Manager) GitFetch(remote string, prune bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer invalidateGitShowMemoForDir(m.RootDir)

	args := []string{"fetch"}
	if strings.TrimSpace(remote) == "" {
		args = append(args, "--all")
	} else {
		if err := rejectLeadingDash("リモート名", remote); err != nil {
			return "", err
		}
		args = append(args, strings.TrimSpace(remote))
	}
	if prune {
		args = append(args, "--prune")
	}
	return runGitNetwork(m.RootDir, args...)
}

func (m *Manager) GitPull(remote, branch string, rebase bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer invalidateGitShowMemoForDir(m.RootDir)

	args := []string{"pull"}
	if rebase {
		args = append(args, "--rebase")
	}
	remote = strings.TrimSpace(remote)
	branch = strings.TrimSpace(branch)
	if remote != "" {
		if err := rejectLeadingDash("リモート名", remote); err != nil {
			return "", err
		}
		args = append(args, remote)
		if branch != "" {
			if err := rejectLeadingDash("ブランチ名", branch); err != nil {
				return "", err
			}
			args = append(args, branch)
		}
	}
	return runGitNetwork(m.RootDir, args...)
}

func (m *Manager) GitPush(remote, branch string, setUpstream, pushTags, forceWithLease bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()
	defer invalidateGitShowMemoForDir(m.RootDir)

	args := []string{"push"}
	if forceWithLease {
		args = append(args, "--force-with-lease")
	}
	if pushTags {
		args = append(args, "--tags")
	}

	remote = strings.TrimSpace(remote)
	branch = strings.TrimSpace(branch)

	hasUpstream := false
	if up, err := runGit(m.RootDir, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{u}"); err == nil && strings.TrimSpace(up) != "" {
		hasUpstream = true
	}

	if !hasUpstream || setUpstream {
		if remote == "" {
			remotes := m.listRemotesInternal()
			if len(remotes) == 0 {
				return "", fmt.Errorf("Push 先のリモートが設定されていません。先に「リモート管理」から origin 等を追加してください")
			}
			remote = remotes[0].Name
			for _, rm := range remotes {
				if rm.Name == "origin" {
					remote = "origin"
					break
				}
			}
		}
		if branch == "" {
			if cur, err := runGit(m.RootDir, "branch", "--show-current"); err == nil {
				branch = strings.TrimSpace(cur)
			}
		}
		args = append(args, "-u")
	}

	if remote != "" {
		if err := rejectLeadingDash("リモート名", remote); err != nil {
			return "", err
		}
		args = append(args, remote)
		if branch != "" {
			if err := rejectLeadingDash("ブランチ名", branch); err != nil {
				return "", err
			}
			args = append(args, branch)
		}
	}
	return runGitNetwork(m.RootDir, args...)
}

func (m *Manager) GitStashOp(action, ref, message string, includeUntracked bool) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	switch action {
	case "push":
		defer invalidateGitShowMemoForDir(m.RootDir)
		args := []string{"stash", "push"}
		if includeUntracked {
			args = append(args, "-u")
		}
		if strings.TrimSpace(message) != "" {
			args = append(args, "-m", strings.TrimSpace(message))
		}
		return runGit(m.RootDir, args...)
	case "pop", "apply", "drop":
		defer invalidateGitShowMemoForDir(m.RootDir)
		if strings.TrimSpace(ref) == "" {
			ref = "stash@{0}"
		}
		if err := rejectLeadingDash("Stash 参照", ref); err != nil {
			return "", err
		}
		return runGit(m.RootDir, "stash", action, ref)
	case "show":
		if strings.TrimSpace(ref) == "" {
			ref = "stash@{0}"
		}
		if err := rejectLeadingDash("Stash 参照", ref); err != nil {
			return "", err
		}
		if out, trunc, err := runGitCtx(context.Background(), m.RootDir, maxGitSingleDiffBytes, "stash", "show", "-p", "-u", "--unified=3", ref); err == nil {
			capped, _ := capUnifiedDiffLines(out, maxGitSingleDiffLines)
			if trunc && !strings.HasSuffix(capped, "省略しました)") {
				capped += "\n... (高速・省メモリ保護のため以降の差分を省略しました)"
			}
			return capped, nil
		}
		out, _, err := runGitCtx(context.Background(), m.RootDir, maxGitSingleDiffBytes, "stash", "show", "-p", "--unified=3", ref)
		capped, _ := capUnifiedDiffLines(out, maxGitSingleDiffLines)
		return capped, err
	default:
		return "", fmt.Errorf("unknown stash action: %s", action)
	}
}

func (m *Manager) GitTagOp(action, tagName, targetRef, message string) (string, error) {
	gitMutationMu.Lock()
	defer gitMutationMu.Unlock()

	if err := rejectLeadingDash("タグ名", tagName); err != nil {
		return "", err
	}
	defer invalidateGitShowMemoForDir(m.RootDir)
	switch action {
	case "create":
		m.ensureGitAuthorLocked()
		var args []string
		if strings.TrimSpace(message) != "" {
			args = []string{"tag", "-a", tagName, "-m", strings.TrimSpace(message)}
		} else {
			args = []string{"tag", tagName}
		}
		if strings.TrimSpace(targetRef) != "" {
			if err := rejectLeadingDash("対象コミット", targetRef); err != nil {
				return "", err
			}
			args = append(args, strings.TrimSpace(targetRef))
		}
		return runGit(m.RootDir, args...)
	case "delete":
		return runGit(m.RootDir, "tag", "-d", tagName)
	default:
		return "", fmt.Errorf("unknown tag action: %s", action)
	}
}
