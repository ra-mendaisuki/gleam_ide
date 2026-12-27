package toolchain

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"gleam-ide/internal/gleam"
	"gleam-ide/internal/procutil"
)

// HexSyncOptions configures dependency synchronization against Hex.pm and local caches.
type HexSyncOptions struct {
	UpgradeLatest bool
	OnlyPackages  []string
	APIBaseURL    string
	RepoBaseURL   string
	CacheDir      string
	HTTPClient    *http.Client
}

// SyncedPackageInfo describes one synchronized external Gleam package.
type SyncedPackageInfo struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Constraint  string   `json:"constraint,omitempty"`
	Source      string   `json:"source"` // "hex.pm", "cache", "workspace", "gleam_cli"
	ModuleCount int      `json:"moduleCount"`
	Modules     []string `json:"modules,omitempty"`
}

// HexSyncResult summarizes a dependency synchronization run.
type HexSyncResult struct {
	Success      bool                `json:"success"`
	Packages     []SyncedPackageInfo `json:"packages"`
	TotalModules int                 `json:"totalModules"`
	CacheDir     string              `json:"cacheDir"`
	DurationMs   float64             `json:"durationMs"`
	Logs         string              `json:"logs"`
}

type hexAPIPackageResponse struct {
	Name     string `json:"name"`
	Releases []struct {
		Version string `json:"version"`
	} `json:"releases"`
}

// DefaultHexCacheDir returns the persistent user-local Hex source cache directory.
func DefaultHexCacheDir() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "GleamStudioIDE", "hex_cache")
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "GleamStudioIDE", "hex_cache")
	}
	return filepath.Join(os.TempDir(), "GleamStudioIDE", "hex_cache")
}

// SyncDependencies resolves, downloads, caches, and extracts Gleam package sources (gleam_stdlib & external Hex libraries)
// into build/packages/<pkg>/ so the IDE always adapts to the latest external library syntax and APIs.
func (m *Manager) SyncDependencies(ctx context.Context, workspaceDir string, opts HexSyncOptions) (*HexSyncResult, error) {
	start := time.Now()
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
	}

	apiBase := strings.TrimRight(opts.APIBaseURL, "/")
	if apiBase == "" {
		apiBase = strings.TrimRight(m.HexAPIBaseURL, "/")
	}
	if apiBase == "" {
		apiBase = "https://hex.pm"
	}

	repoBase := strings.TrimRight(opts.RepoBaseURL, "/")
	if repoBase == "" {
		repoBase = strings.TrimRight(m.HexRepoBaseURL, "/")
	}
	if repoBase == "" {
		repoBase = "https://repo.hex.pm"
	}

	cacheDir := opts.CacheDir
	if cacheDir == "" {
		cacheDir = m.HexCacheDir
	}
	if cacheDir == "" {
		cacheDir = DefaultHexCacheDir()
	}
	_ = os.MkdirAll(cacheDir, 0755)

	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}

	var logBuf strings.Builder
	res := &HexSyncResult{
		CacheDir: cacheDir,
	}

	tomlPath := filepath.Join(workspaceDir, "gleam.toml")
	rawToml, err := os.ReadFile(tomlPath)
	if err != nil {
		return nil, fmt.Errorf("gleam.toml not found in %s", workspaceDir)
	}
	cfg := ParseGleamToml(string(rawToml))

	manifestPins := map[string]string{}
	if rawManifest, mErr := os.ReadFile(filepath.Join(workspaceDir, "manifest.toml")); mErr == nil {
		manifestPins = ParseManifestVersions(string(rawManifest))
	}

	// Optional: if external `gleam` CLI is installed and default Hex endpoints are used, let gleam CLI sync too (with hidden console!).
	usedCustomEndpoints := opts.APIBaseURL != "" || opts.RepoBaseURL != "" || m.HexAPIBaseURL != "" || m.HexRepoBaseURL != ""
	if !usedCustomEndpoints {
		if gleamBin := m.ResolveGleam(); gleamBin != "" {
			subArgs := []string{"deps", "download"}
			if opts.UpgradeLatest {
				subArgs = []string{"deps", "update"}
			}
			cliCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
			cmd := procutil.CommandContext(cliCtx, gleamBin, subArgs...)
			cmd.Dir = workspaceDir
			out, cliErr := cmd.CombinedOutput()
			cancel()
			if len(out) > 0 {
				logBuf.WriteString(strings.TrimSpace(string(out)) + "\n")
			}
			if cliErr == nil {
				logBuf.WriteString("✓ gleam CLI synced dependencies.\n")
			}
		}
	}

	// Build initial dependency queue from gleam.toml (+ gleam_stdlib)
	type depReq struct {
		name       string
		constraint string
	}
	var queue []depReq
	queued := map[string]string{}

	enqueue := func(name, constraint string) {
		name = strings.TrimSpace(name)
		if name == "" || name == cfg.Name {
			return
		}
		if _, exists := queued[name]; exists {
			return
		}
		queued[name] = constraint
		queue = append(queue, depReq{name: name, constraint: constraint})
	}

	onlySet := map[string]bool{}
	for _, p := range opts.OnlyPackages {
		p = strings.TrimSpace(p)
		if p != "" {
			onlySet[p] = true
		}
	}

	if len(onlySet) > 0 {
		for p := range onlySet {
			c := cfg.Dependencies[p]
			if c == "" {
				c = cfg.DevDependencies[p]
			}
			enqueue(p, c)
		}
	} else {
		// Always keep gleam_stdlib synchronized!
		if c, ok := cfg.Dependencies["gleam_stdlib"]; ok {
			enqueue("gleam_stdlib", c)
		} else {
			enqueue("gleam_stdlib", ">= 0.44.0 and < 2.0.0")
		}
		var depNames []string
		for k := range cfg.Dependencies {
			depNames = append(depNames, k)
		}
		sort.Strings(depNames)
		for _, k := range depNames {
			enqueue(k, cfg.Dependencies[k])
		}
		var devNames []string
		for k := range cfg.DevDependencies {
			devNames = append(devNames, k)
		}
		sort.Strings(devNames)
		for _, k := range devNames {
			enqueue(k, cfg.DevDependencies[k])
		}
	}

	buildPkgsDir := filepath.Join(workspaceDir, "build", "packages")
	_ = os.MkdirAll(buildPkgsDir, 0755)

	resolvedVersions := map[string]string{}
	visited := map[string]bool{}
	const maxPackages = 48

	for len(queue) > 0 && len(visited) < maxPackages {
		item := queue[0]
		queue = queue[1:]
		if visited[item.name] {
			continue
		}
		visited[item.name] = true

		wsPkgDir := filepath.Join(buildPkgsDir, item.name)
		wsSrcDir := filepath.Join(wsPkgDir, "src")

		// 1. If not upgrading to latest and workspace build/packages/<pkg>/src already has .gleam files, index directly!
		if !opts.UpgradeLatest {
			if mods := listPackageGleamModules(wsSrcDir); len(mods) > 0 {
				ver := readInstalledPkgVersion(wsPkgDir, manifestPins[item.name])
				resolvedVersions[item.name] = ver
				res.Packages = append(res.Packages, SyncedPackageInfo{
					Name:        item.name,
					Version:     ver,
					Constraint:  item.constraint,
					Source:      "workspace",
					ModuleCount: len(mods),
					Modules:     mods,
				})
				res.TotalModules += len(mods)
				enqueueTransitiveDeps(wsPkgDir, enqueue)
				continue
			}
		}

		// 2. Determine target version (query Hex.pm API first when upgrading or online; fallback to cache/manifest offline!)
		targetVer := ""
		sourceKind := "hex.pm"

		if !opts.UpgradeLatest && manifestPins[item.name] != "" {
			if cachedDir := filepath.Join(cacheDir, item.name+"-"+manifestPins[item.name]); dirHasGleamSrc(cachedDir) {
				targetVer = manifestPins[item.name]
				sourceKind = "cache"
			}
		}

		if targetVer == "" {
			ver, apiErr := fetchBestHexVersion(ctx, client, apiBase, item.name, item.constraint, manifestPins[item.name], opts.UpgradeLatest)
			if apiErr == nil && ver != "" {
				targetVer = ver
			} else {
				// Offline fallback: check global cache for highest version matching constraint
				if cachedDir, cachedVer := FindCachedHexPackageDir(cacheDir, item.name, item.constraint); cachedDir != "" {
					targetVer = cachedVer
					sourceKind = "cache"
					logBuf.WriteString(fmt.Sprintf("• %s v%s: using offline global cache (%v)\n", item.name, cachedVer, apiErr))
				} else if mods := listPackageGleamModules(wsSrcDir); len(mods) > 0 {
					ver := readInstalledPkgVersion(wsPkgDir, "local")
					resolvedVersions[item.name] = ver
					res.Packages = append(res.Packages, SyncedPackageInfo{
						Name:        item.name,
						Version:     ver,
						Constraint:  item.constraint,
						Source:      "workspace",
						ModuleCount: len(mods),
						Modules:     mods,
					})
					res.TotalModules += len(mods)
					continue
				} else {
					logBuf.WriteString(fmt.Sprintf("⚠ %s (%s): failed to resolve from Hex (%v)\n", item.name, item.constraint, apiErr))
					continue
				}
			}
		}

		// 3. Ensure <cacheDir>/<name>-<targetVer> is populated
		pkgCacheDir := filepath.Join(cacheDir, item.name+"-"+targetVer)
		if !dirHasGleamSrc(pkgCacheDir) {
			if dlErr := downloadAndExtractHexTarball(ctx, client, repoBase, item.name, targetVer, pkgCacheDir); dlErr != nil {
				// Fallback to any cached version if tarball download failed
				if fallbackDir, fallbackVer := FindCachedHexPackageDir(cacheDir, item.name, item.constraint); fallbackDir != "" {
					pkgCacheDir = fallbackDir
					targetVer = fallbackVer
					sourceKind = "cache"
				} else {
					logBuf.WriteString(fmt.Sprintf("⚠ %s v%s: tarball download failed (%v)\n", item.name, targetVer, dlErr))
					continue
				}
			} else {
				sourceKind = "hex.pm"
			}
		} else if sourceKind != "cache" {
			sourceKind = "cache"
		}

		// 4. Materialize into <workspaceDir>/build/packages/<name>/
		if err := copyPackageDirClean(pkgCacheDir, wsPkgDir); err != nil {
			logBuf.WriteString(fmt.Sprintf("⚠ %s v%s: failed copying into workspace (%v)\n", item.name, targetVer, err))
			continue
		}

		mods := listPackageGleamModules(wsSrcDir)
		resolvedVersions[item.name] = targetVer
		res.Packages = append(res.Packages, SyncedPackageInfo{
			Name:        item.name,
			Version:     targetVer,
			Constraint:  item.constraint,
			Source:      sourceKind,
			ModuleCount: len(mods),
			Modules:     mods,
		})
		res.TotalModules += len(mods)
		logBuf.WriteString(fmt.Sprintf("✓ Synced %s v%s (%s, %d modules)\n", item.name, targetVer, sourceKind, len(mods)))

		// 5. Queue transitive Gleam dependencies from this package's gleam.toml
		enqueueTransitiveDeps(wsPkgDir, enqueue)
	}

	// Update build/packages/packages.toml so workspace package cache mtime invalidates cleanly
	if len(resolvedVersions) > 0 {
		writePackagesTomlStamp(filepath.Join(buildPkgsDir, "packages.toml"), resolvedVersions)
	}

	res.Success = len(res.Packages) > 0 || len(queue) == 0
	res.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
	res.Logs = logBuf.String()
	return res, nil
}

func enqueueTransitiveDeps(pkgDir string, enqueue func(name, constraint string)) {
	raw, err := os.ReadFile(filepath.Join(pkgDir, "gleam.toml"))
	if err != nil {
		return
	}
	subCfg := ParseGleamToml(string(raw))
	var names []string
	for k := range subCfg.Dependencies {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		enqueue(k, subCfg.Dependencies[k])
	}
}

func writePackagesTomlStamp(stampPath string, versions map[string]string) {
	// Merge with existing packages.toml entries if present
	merged := map[string]string{}
	if existing, err := os.ReadFile(stampPath); err == nil {
		for _, line := range strings.Split(strings.ReplaceAll(string(existing), "\r\n", "\n"), "\n") {
			m := kvRegex.FindStringSubmatch(strings.TrimSpace(line))
			if len(m) == 3 {
				merged[m[1]] = stripTomlCommentAndQuotes(m[2])
			}
		}
	}
	for k, v := range versions {
		merged[k] = v
	}
	var names []string
	for k := range merged {
		names = append(names, k)
	}
	sort.Strings(names)
	var sb strings.Builder
	sb.WriteString("[packages]\n")
	for _, k := range names {
		sb.WriteString(fmt.Sprintf("%s = %q\n", k, merged[k]))
	}
	_ = os.MkdirAll(filepath.Dir(stampPath), 0755)
	_ = os.WriteFile(stampPath, []byte(sb.String()), 0644)
	now := time.Now()
	_ = os.Chtimes(filepath.Dir(stampPath), now, now)
}

func fetchBestHexVersion(ctx context.Context, client *http.Client, apiBase, pkgName, constraint, pinnedVer string, upgradeLatest bool) (string, error) {
	url := fmt.Sprintf("%s/api/packages/%s", apiBase, pkgName)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "GleamStudioIDE/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, url)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", err
	}
	var meta hexAPIPackageResponse
	if err := json.Unmarshal(body, &meta); err != nil {
		return "", err
	}
	if len(meta.Releases) == 0 {
		return "", fmt.Errorf("no releases listed for %s", pkgName)
	}

	// If not upgrading and manifest.toml pins an exact version available on Hex, honor it
	if !upgradeLatest && pinnedVer != "" {
		for _, r := range meta.Releases {
			if r.Version == pinnedVer {
				return pinnedVer, nil
			}
		}
	}

	var matching []string
	var allStable []string
	for _, r := range meta.Releases {
		v := strings.TrimSpace(r.Version)
		if v == "" {
			continue
		}
		isPrerelease := strings.Contains(v, "-")
		if !isPrerelease {
			allStable = append(allStable, v)
		}
		if !isPrerelease && MatchesGleamConstraint(v, constraint) {
			matching = append(matching, v)
		}
	}

	// When UpgradeLatest is explicitly requested, prefer highest matching constraint; if constraint was outdated, take latest stable!
	candidates := matching
	if len(candidates) == 0 {
		candidates = allStable
	}
	if len(candidates) == 0 {
		return meta.Releases[0].Version, nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return CompareSemVer(candidates[i], candidates[j]) > 0
	})
	return candidates[0], nil
}

func downloadAndExtractHexTarball(ctx context.Context, client *http.Client, repoBase, pkgName, version, destDir string) error {
	url := fmt.Sprintf("%s/tarballs/%s-%s.tar", repoBase, pkgName, version)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "GleamStudioIDE/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, url)
	}

	outerBytes, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return err
	}

	// Hex outer .tar contains `contents.tar.gz`
	outerTar := tar.NewReader(bytes.NewReader(outerBytes))
	var contentsGz []byte
	for {
		hdr, tErr := outerTar.Next()
		if tErr == io.EOF {
			break
		}
		if tErr != nil {
			return tErr
		}
		if filepath.Base(hdr.Name) == "contents.tar.gz" {
			contentsGz, err = io.ReadAll(io.LimitReader(outerTar, 32*1024*1024))
			if err != nil {
				return err
			}
			break
		}
	}
	if len(contentsGz) == 0 {
		return fmt.Errorf("contents.tar.gz missing in %s-%s.tar", pkgName, version)
	}

	gzReader, err := gzip.NewReader(bytes.NewReader(contentsGz))
	if err != nil {
		return err
	}
	defer gzReader.Close()

	tmpDir := destDir + ".tmp-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	_ = os.RemoveAll(tmpDir)
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	innerTar := tar.NewReader(gzReader)
	absTmp, err := filepath.Abs(tmpDir)
	if err != nil {
		return err
	}
	prefixGuard := strings.ToLower(absTmp + string(filepath.Separator))

	extractedCount := 0
	for {
		hdr, tErr := innerTar.Next()
		if tErr == io.EOF {
			break
		}
		if tErr != nil {
			return tErr
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		relClean := filepath.ToSlash(filepath.Clean(strings.TrimLeft(hdr.Name, "./\\")))
		if relClean == "." || strings.HasPrefix(relClean, "../") || strings.Contains(relClean, "/../") {
			continue
		}
		if !shouldExtractPackageFile(relClean) {
			continue
		}

		targetPath := filepath.Join(absTmp, filepath.FromSlash(relClean))
		absTarget, aErr := filepath.Abs(targetPath)
		if aErr != nil || !strings.HasPrefix(strings.ToLower(absTarget), prefixGuard) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(absTarget), 0755); err != nil {
			return err
		}
		data, rErr := io.ReadAll(io.LimitReader(innerTar, 4*1024*1024))
		if rErr != nil {
			return rErr
		}
		if err := os.WriteFile(absTarget, data, 0644); err != nil {
			return err
		}
		extractedCount++
	}

	if extractedCount == 0 {
		return fmt.Errorf("no Gleam source files extracted for %s-%s", pkgName, version)
	}

	_ = os.RemoveAll(destDir)
	if err := os.MkdirAll(filepath.Dir(destDir), 0755); err != nil {
		return err
	}
	return os.Rename(tmpDir, destDir)
}

func shouldExtractPackageFile(relSlash string) bool {
	base := strings.ToLower(filepath.Base(relSlash))
	if base == "gleam.toml" || base == "readme.md" || strings.HasPrefix(base, "license") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(relSlash))
	switch ext {
	case ".gleam", ".mjs", ".js", ".d.ts", ".erl", ".hrl":
		return true
	}
	return false
}

// FindCachedHexPackageDir returns the highest-version cached package directory in cacheDir matching constraint.
func FindCachedHexPackageDir(cacheDir, pkgName, constraint string) (string, string) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return "", ""
	}
	prefix := pkgName + "-"
	type cand struct {
		dir string
		ver string
	}
	var matching []cand
	var all []cand
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		ver := strings.TrimPrefix(e.Name(), prefix)
		full := filepath.Join(cacheDir, e.Name())
		if !dirHasGleamSrc(full) {
			continue
		}
		all = append(all, cand{dir: full, ver: ver})
		if MatchesGleamConstraint(ver, constraint) {
			matching = append(matching, cand{dir: full, ver: ver})
		}
	}
	pick := matching
	if len(pick) == 0 {
		pick = all
	}
	if len(pick) == 0 {
		return "", ""
	}
	sort.Slice(pick, func(i, j int) bool {
		return CompareSemVer(pick[i].ver, pick[j].ver) > 0
	})
	return pick[0].dir, pick[0].ver
}

func dirHasGleamSrc(pkgDir string) bool {
	info, err := os.Stat(filepath.Join(pkgDir, "src"))
	return err == nil && info.IsDir()
}

func listPackageGleamModules(srcDir string) []string {
	var mods []string
	_ = filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".gleam") {
			return nil
		}
		rel, rErr := filepath.Rel(srcDir, path)
		if rErr == nil {
			mods = append(mods, gleam.ModuleNameFromPath("src/"+filepath.ToSlash(rel)))
		}
		return nil
	})
	sort.Strings(mods)
	return mods
}

func readInstalledPkgVersion(pkgDir, fallback string) string {
	if raw, err := os.ReadFile(filepath.Join(pkgDir, "gleam.toml")); err == nil {
		cfg := ParseGleamToml(string(raw))
		if cfg.Version != "" {
			return cfg.Version
		}
	}
	if fallback != "" {
		return fallback
	}
	return "latest"
}

func copyPackageDirClean(srcDir, dstDir string) error {
	_ = os.RemoveAll(dstDir)
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, rErr := filepath.Rel(srcDir, path)
		if rErr != nil {
			return rErr
		}
		target := filepath.Join(dstDir, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
}

var (
	manifestPkgNameRe = regexp.MustCompile(`name\s*=\s*"([^"]+)"`)
	manifestPkgVerRe  = regexp.MustCompile(`version\s*=\s*"([^"]+)"`)
)

// ParseManifestVersions extracts pinned package versions from Gleam's manifest.toml.
func ParseManifestVersions(raw string) map[string]string {
	pins := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, "name") || !strings.Contains(trimmed, "version") {
			continue
		}
		nm := manifestPkgNameRe.FindStringSubmatch(trimmed)
		vm := manifestPkgVerRe.FindStringSubmatch(trimmed)
		if len(nm) == 2 && len(vm) == 2 {
			pins[nm[1]] = vm[1]
		}
	}
	return pins
}

// CompareSemVer compares two semantic versions ("1.17.0" > "1.9.2").
func CompareSemVer(a, b string) int {
	pa := parseSemVerNums(a)
	pb := parseSemVerNums(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			if pa[i] > pb[i] {
				return 1
			}
			return -1
		}
	}
	// Pre-release has lower precedence than normal release
	aPre := strings.Contains(a, "-")
	bPre := strings.Contains(b, "-")
	if aPre != bPre {
		if aPre {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func parseSemVerNums(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, _ := strconv.Atoi(parts[i])
		out[i] = n
	}
	return out
}

// MatchesGleamConstraint evaluates Hex / Gleam version constraints such as `>= 0.44.0 and < 2.0.0`, `~> 1.2`, `^1.0.0`.
func MatchesGleamConstraint(version, constraint string) bool {
	c := strings.TrimSpace(constraint)
	if c == "" || c == "*" || c == "latest" {
		return true
	}
	// Split compound `and` / `,` clauses
	normalized := strings.ReplaceAll(c, " and ", ",")
	clauses := strings.Split(normalized, ",")
	for _, rawClause := range clauses {
		cl := strings.TrimSpace(rawClause)
		if cl == "" {
			continue
		}
		if strings.Contains(cl, " or ") {
			orOK := false
			for _, sub := range strings.Split(cl, " or ") {
				if matchSingleSemVerClause(version, strings.TrimSpace(sub)) {
					orOK = true
					break
				}
			}
			if !orOK {
				return false
			}
			continue
		}
		if !matchSingleSemVerClause(version, cl) {
			return false
		}
	}
	return true
}

func matchSingleSemVerClause(version, cl string) bool {
	switch {
	case strings.HasPrefix(cl, ">="):
		return CompareSemVer(version, strings.TrimSpace(cl[2:])) >= 0
	case strings.HasPrefix(cl, "<="):
		return CompareSemVer(version, strings.TrimSpace(cl[2:])) <= 0
	case strings.HasPrefix(cl, "!="):
		return CompareSemVer(version, strings.TrimSpace(cl[2:])) != 0
	case strings.HasPrefix(cl, "=="):
		return CompareSemVer(version, strings.TrimSpace(cl[2:])) == 0
	case strings.HasPrefix(cl, ">"):
		return CompareSemVer(version, strings.TrimSpace(cl[1:])) > 0
	case strings.HasPrefix(cl, "<"):
		return CompareSemVer(version, strings.TrimSpace(cl[1:])) < 0
	case strings.HasPrefix(cl, "~>"):
		target := strings.TrimSpace(cl[2:])
		nums := parseSemVerNums(target)
		dots := strings.Count(target, ".")
		var upper string
		if dots <= 1 {
			upper = fmt.Sprintf("%d.0.0", nums[0]+1)
		} else {
			upper = fmt.Sprintf("%d.%d.0", nums[0], nums[1]+1)
		}
		return CompareSemVer(version, target) >= 0 && CompareSemVer(version, upper) < 0
	case strings.HasPrefix(cl, "^"):
		target := strings.TrimSpace(cl[1:])
		nums := parseSemVerNums(target)
		var upper string
		if nums[0] > 0 {
			upper = fmt.Sprintf("%d.0.0", nums[0]+1)
		} else if nums[1] > 0 {
			upper = fmt.Sprintf("0.%d.0", nums[1]+1)
		} else {
			upper = fmt.Sprintf("0.0.%d", nums[2]+1)
		}
		return CompareSemVer(version, target) >= 0 && CompareSemVer(version, upper) < 0
	default:
		return CompareSemVer(version, cl) == 0
	}
}
