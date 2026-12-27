package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FileNode represents a file or directory in the IDE Project Explorer.
type FileNode struct {
	Name      string      `json:"name"`
	Path      string      `json:"path"` // workspace-relative forward-slash path
	IsDir     bool        `json:"isDir"`
	Size      int64       `json:"size,omitempty"`
	Ext       string      `json:"ext,omitempty"`
	GitStatus string      `json:"gitStatus,omitempty"`
	Children  []*FileNode `json:"children,omitempty"`
}

// SearchMatch represents a single line match in Workspace Full-Text / Regex Search.
type SearchMatch struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	EndCol  int    `json:"endCol"`
	Preview string `json:"preview"`
}

// SearchOptions configures workspace-wide search & replace.
type SearchOptions struct {
	Query         string `json:"query"`
	Replacement   string `json:"replacement,omitempty"`
	IsRegex       bool   `json:"isRegex"`
	CaseSensitive bool   `json:"caseSensitive"`
	IncludeGlob   string `json:"includeGlob,omitempty"`
}

// Manager manages the active Gleam project directory on disk.
type Manager struct {
	RootDir          string
	ExternalCacheDir string

	pkgCacheMu  sync.Mutex
	pkgStampKey string
	pkgStatAt   time.Time
	pkgSources  map[string]string
	pkgVirtual  map[string]string // virtual rel ("build/packages/...") -> abs path in ExternalCacheDir

	srcCacheMu   sync.Mutex
	srcCacheAt   time.Time
	projGleam    map[string]string
	projAllFiles map[string]bool
	cachedToml   string
	hasTomlCache bool
}

func defaultGlobalHexCacheDir() string {
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "GleamStudioIDE", "hex_cache")
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "GleamStudioIDE", "hex_cache")
	}
	return filepath.Join(os.TempDir(), "GleamStudioIDE", "hex_cache")
}

func NewManager(rootDir string) (*Manager, error) {
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, err
	}
	return &Manager{
		RootDir:          abs,
		ExternalCacheDir: defaultGlobalHexCacheDir(),
	}, nil
}

// InvalidateSourceCache clears the in-memory workspace source & file-set snapshot after any disk or Git mutation.
func (m *Manager) InvalidateSourceCache() {
	if m == nil {
		return
	}
	m.srcCacheMu.Lock()
	m.projGleam = nil
	m.projAllFiles = nil
	m.hasTomlCache = false
	m.srcCacheAt = time.Time{}
	m.srcCacheMu.Unlock()
}

// ReadGleamTomlCached returns gleam.toml from memory during rapid typing without hitting disk on every keystroke.
func (m *Manager) ReadGleamTomlCached() (string, error) {
	m.srcCacheMu.Lock()
	if m.hasTomlCache && time.Since(m.srcCacheAt) < 4*time.Second {
		val := m.cachedToml
		m.srcCacheMu.Unlock()
		return val, nil
	}
	m.srcCacheMu.Unlock()

	raw, err := m.ReadFile("gleam.toml")
	if err != nil {
		return "", err
	}
	m.srcCacheMu.Lock()
	m.cachedToml = raw
	m.hasTomlCache = true
	m.srcCacheMu.Unlock()
	return raw, nil
}

// InvalidatePackageCache forces the next workspace analysis to reload build/packages & global Hex cache sources.
func (m *Manager) InvalidatePackageCache() {
	m.pkgCacheMu.Lock()
	m.pkgStampKey = ""
	m.pkgStatAt = time.Time{}
	m.pkgSources = nil
	m.pkgVirtual = nil
	m.pkgCacheMu.Unlock()
	m.InvalidateSourceCache()
}

// ResolveVirtualPackageFile maps a virtual "build/packages/<pkg>/..." path to a cached file in ExternalCacheDir if present.
func (m *Manager) ResolveVirtualPackageFile(rel string) string {
	norm := filepath.ToSlash(strings.TrimPrefix(rel, "./"))
	m.pkgCacheMu.Lock()
	abs := m.pkgVirtual[norm]
	m.pkgCacheMu.Unlock()
	if abs != "" {
		return abs
	}
	return ""
}

func (m *Manager) SafePath(rel string) (string, error) {
	cleanRel := filepath.Clean(filepath.FromSlash(rel))
	if cleanRel == "." {
		return m.RootDir, nil
	}
	full := filepath.Join(m.RootDir, cleanRel)
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	rootPrefix := m.RootDir
	if !strings.HasSuffix(rootPrefix, string(filepath.Separator)) {
		rootPrefix += string(filepath.Separator)
	}
	if absFull != m.RootDir && !strings.HasPrefix(strings.ToLower(absFull), strings.ToLower(rootPrefix)) {
		return "", fmt.Errorf("access outside workspace root is denied: %s", rel)
	}
	return absFull, nil
}

// Tree builds the project file tree annotated with Git file statuses.
func (m *Manager) Tree(includeBuild bool, gitStatuses map[string]string) (*FileNode, error) {
	return m.buildNode(m.RootDir, "", includeBuild, gitStatuses)
}

func (m *Manager) buildNode(absPath, relPath string, includeBuild bool, gitStatuses map[string]string) (*FileNode, error) {
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, err
	}
	node := &FileNode{
		Name:  info.Name(),
		Path:  relPath,
		IsDir: info.IsDir(),
	}
	if !info.IsDir() {
		node.Size = info.Size()
		node.Ext = strings.ToLower(filepath.Ext(info.Name()))
		if st, ok := gitStatuses[relPath]; ok {
			node.GitStatus = st
		}
		return node, nil
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		return node, nil
	}
	var dirs, files []*FileNode
	for _, entry := range entries {
		name := entry.Name()
		if name == ".git" || name == "node_modules" || name == ".DS_Store" {
			continue
		}
		if !includeBuild && name == "build" && relPath == "" {
			continue
		}
		childRel := name
		if relPath != "" {
			childRel = relPath + "/" + name
		}
		childNode, err := m.buildNode(filepath.Join(absPath, name), childRel, includeBuild, gitStatuses)
		if err != nil {
			continue
		}
		if childNode.IsDir {
			dirs = append(dirs, childNode)
		} else {
			files = append(files, childNode)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	sort.Slice(files, func(i, j int) bool { return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name) })
	node.Children = append(dirs, files...)
	return node, nil
}

// loadCachedPackageSources returns build/packages/*/src/**/*.gleam (plus global Hex cache fallback for gleam.toml deps)
// cached by packages.toml, gleam.toml, & directory mtime.
func (m *Manager) loadCachedPackageSources() map[string]string {
	m.pkgCacheMu.Lock()
	if m.pkgSources != nil && time.Since(m.pkgStatAt) < 3*time.Second {
		cached := m.pkgSources
		m.pkgCacheMu.Unlock()
		return cached
	}
	m.pkgCacheMu.Unlock()

	pkgDir := filepath.Join(m.RootDir, "build", "packages")
	var stampParts []string
	if dirInfo, err := os.Stat(pkgDir); err == nil && dirInfo.IsDir() {
		stampParts = append(stampParts, fmt.Sprintf("d:%d", dirInfo.ModTime().UnixNano()))
		if tomlInfo, tErr := os.Stat(filepath.Join(pkgDir, "packages.toml")); tErr == nil {
			stampParts = append(stampParts, fmt.Sprintf("pt:%d:%d", tomlInfo.Size(), tomlInfo.ModTime().UnixNano()))
		}
	}
	gleamTomlPath := filepath.Join(m.RootDir, "gleam.toml")
	if gtInfo, gErr := os.Stat(gleamTomlPath); gErr == nil {
		stampParts = append(stampParts, fmt.Sprintf("gt:%d:%d", gtInfo.Size(), gtInfo.ModTime().UnixNano()))
	}
	cacheDir := m.ExternalCacheDir
	if cacheDir != "" {
		if cInfo, cErr := os.Stat(cacheDir); cErr == nil && cInfo.IsDir() {
			stampParts = append(stampParts, fmt.Sprintf("hc:%d", cInfo.ModTime().UnixNano()))
		}
	}
	stamp := strings.Join(stampParts, "|")

	m.pkgCacheMu.Lock()
	if m.pkgSources != nil && m.pkgStampKey == stamp && stamp != "" {
		m.pkgStatAt = time.Now()
		cached := m.pkgSources
		m.pkgCacheMu.Unlock()
		return cached
	}
	m.pkgCacheMu.Unlock()

	loaded := map[string]string{}
	virtualPaths := map[string]string{}
	foundLocalPkgs := map[string]bool{}

	if dirInfo, err := os.Stat(pkgDir); err == nil && dirInfo.IsDir() {
		_ = filepath.Walk(pkgDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, rErr := filepath.Rel(m.RootDir, path)
			if rErr != nil {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if strings.HasSuffix(relSlash, ".gleam") && strings.Contains(relSlash, "/src/") {
				if data, err := os.ReadFile(path); err == nil {
					loaded[relSlash] = string(data)
					rest := strings.TrimPrefix(relSlash, "build/packages/")
					if slashIdx := strings.IndexByte(rest, '/'); slashIdx > 0 {
						foundLocalPkgs[rest[:slashIdx]] = true
					}
				}
			}
			return nil
		})
	}

	// Zero-latency global Hex cache fallback for dependencies declared in gleam.toml (including gleam_stdlib)
	if cacheDir != "" {
		wantedPkgs := extractDeclaredDepNames(gleamTomlPath)
		for _, pkgName := range wantedPkgs {
			if foundLocalPkgs[pkgName] {
				continue
			}
			cachedPkgDir := pickLatestCachedPkgDir(cacheDir, pkgName)
			if cachedPkgDir == "" {
				continue
			}
			srcRoot := filepath.Join(cachedPkgDir, "src")
			_ = filepath.Walk(srcRoot, func(path string, info os.FileInfo, err error) error {
				if err != nil || info.IsDir() || !strings.HasSuffix(path, ".gleam") {
					return nil
				}
				relSub, rErr := filepath.Rel(srcRoot, path)
				if rErr != nil {
					return nil
				}
				virtRel := "build/packages/" + pkgName + "/src/" + filepath.ToSlash(relSub)
				if data, readErr := os.ReadFile(path); readErr == nil {
					loaded[virtRel] = string(data)
					virtualPaths[virtRel] = path
				}
				return nil
			})
		}
	}

	m.pkgCacheMu.Lock()
	m.pkgStampKey = stamp
	m.pkgStatAt = time.Now()
	m.pkgSources = loaded
	m.pkgVirtual = virtualPaths
	m.pkgCacheMu.Unlock()
	return loaded
}

var simpleDepKeyRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*=`)

func extractDeclaredDepNames(gleamTomlPath string) []string {
	raw, err := os.ReadFile(gleamTomlPath)
	if err != nil {
		return nil
	}
	seen := map[string]bool{"gleam_stdlib": true}
	var out []string
	out = append(out, "gleam_stdlib")
	section := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			continue
		}
		if section == "dependencies" || section == "dev-dependencies" || section == "dev_dependencies" {
			if m := simpleDepKeyRe.FindStringSubmatch(trimmed); len(m) == 2 && !seen[m[1]] {
				seen[m[1]] = true
				out = append(out, m[1])
			}
		}
	}
	return out
}

func pickLatestCachedPkgDir(cacheDir, pkgName string) string {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return ""
	}
	prefix := pkgName + "-"
	type cand struct {
		dir string
		ver [3]int
		raw string
	}
	var dirs []cand
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			full := filepath.Join(cacheDir, e.Name())
			if st, sErr := os.Stat(filepath.Join(full, "src")); sErr == nil && st.IsDir() {
				verStr := strings.TrimPrefix(e.Name(), prefix)
				if idx := strings.IndexAny(verStr, "-+"); idx >= 0 {
					verStr = verStr[:idx]
				}
				parts := strings.Split(strings.TrimPrefix(verStr, "v"), ".")
				var nums [3]int
				for i := 0; i < 3 && i < len(parts); i++ {
					nums[i], _ = strconv.Atoi(parts[i])
				}
				dirs = append(dirs, cand{dir: full, ver: nums, raw: e.Name()})
			}
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	sort.Slice(dirs, func(i, j int) bool {
		for k := 0; k < 3; k++ {
			if dirs[i].ver[k] != dirs[j].ver[k] {
				return dirs[i].ver[k] < dirs[j].ver[k]
			}
		}
		return dirs[i].raw < dirs[j].raw
	})
	return dirs[len(dirs)-1].dir
}

// LoadGleamSources reads all .gleam files under src/ and test/ (plus cached installed packages under build/packages/*/src/)
// and tracks all workspace files, using an in-memory snapshot during live typing to eliminate NTFS directory walks.
func (m *Manager) LoadGleamSources(unsavedBuffers map[string]string) (map[string]string, map[string]bool) {
	pkgFiles := m.loadCachedPackageSources()

	m.srcCacheMu.Lock()
	cachedGleam := m.projGleam
	cachedAll := m.projAllFiles
	fresh := cachedGleam != nil && cachedAll != nil && time.Since(m.srcCacheAt) < 4*time.Second
	m.srcCacheMu.Unlock()

	if !fresh {
		diskGleam := map[string]string{}
		diskAll := map[string]bool{}
		_ = filepath.Walk(m.RootDir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			rel, rErr := filepath.Rel(m.RootDir, path)
			if rErr != nil || rel == "." {
				return nil
			}
			relSlash := filepath.ToSlash(rel)
			if info.IsDir() {
				if relSlash == ".git" || relSlash == "node_modules" || relSlash == "build" {
					return filepath.SkipDir
				}
				return nil
			}
			diskAll[relSlash] = true
			if strings.HasSuffix(relSlash, ".gleam") && (strings.HasPrefix(relSlash, "src/") || strings.HasPrefix(relSlash, "test/")) {
				if data, err := os.ReadFile(path); err == nil {
					diskGleam[relSlash] = string(data)
				}
			}
			return nil
		})
		m.srcCacheMu.Lock()
		m.projGleam = diskGleam
		m.projAllFiles = diskAll
		m.srcCacheAt = time.Now()
		cachedGleam = diskGleam
		cachedAll = diskAll
		m.srcCacheMu.Unlock()
	}

	gleamFiles := make(map[string]string, len(pkgFiles)+len(cachedGleam)+len(unsavedBuffers))
	allFiles := make(map[string]bool, len(cachedAll)+len(unsavedBuffers))

	for k, v := range pkgFiles {
		gleamFiles[k] = v
	}
	for k, v := range cachedGleam {
		gleamFiles[k] = v
	}
	for k := range cachedAll {
		allFiles[k] = true
	}

	for rel, content := range unsavedBuffers {
		norm := filepath.ToSlash(rel)
		allFiles[norm] = true
		if strings.HasSuffix(norm, ".gleam") {
			gleamFiles[norm] = content
		}
	}

	return gleamFiles, allFiles
}

func (m *Manager) ReadFile(rel string) (string, error) {
	full, err := m.SafePath(rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(full)
	if err != nil {
		if virt := m.ResolveVirtualPackageFile(rel); virt != "" {
			if vb, vErr := os.ReadFile(virt); vErr == nil {
				return string(vb), nil
			}
		}
		return "", err
	}
	return string(b), nil
}

func (m *Manager) WriteFile(rel, content string) error {
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		return err
	}
	err = os.WriteFile(full, []byte(content), 0644)
	m.InvalidateSourceCache()
	return err
}

func (m *Manager) CreateFolder(rel string) error {
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	err = os.MkdirAll(full, 0755)
	m.InvalidateSourceCache()
	return err
}

func (m *Manager) Rename(oldRel, newRel string) error {
	src, err := m.SafePath(oldRel)
	if err != nil {
		return err
	}
	dst, err := m.SafePath(newRel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	err = os.Rename(src, dst)
	m.InvalidateSourceCache()
	return err
}

func (m *Manager) Delete(rel string) error {
	if rel == "" || rel == "." || rel == "/" {
		return fmt.Errorf("refusing to delete workspace root")
	}
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	err = os.RemoveAll(full)
	m.InvalidateSourceCache()
	return err
}

// Search scans workspace text files for SearchOptions.Query.
func (m *Manager) Search(opts SearchOptions) ([]SearchMatch, error) {
	if opts.Query == "" {
		return nil, nil
	}
	re, err := compileSearchRegex(opts)
	if err != nil {
		return nil, err
	}

	var matches []SearchMatch
	_ = filepath.Walk(m.RootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(m.RootDir, path)
		if rErr != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if info.IsDir() {
			if relSlash == ".git" || relSlash == "build" || relSlash == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Size() > 2*1024*1024 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		if IsKnownBinaryExt(ext) || ext == ".pdf" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp" || ext == ".ico" {
			return nil
		}
		if opts.IncludeGlob != "" && !matchSimpleGlob(opts.IncludeGlob, relSlash) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || isBinaryBuffer(data) {
			return nil
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		for idx, line := range lines {
			locs := re.FindAllStringIndex(line, -1)
			for _, loc := range locs {
				matches = append(matches, SearchMatch{
					File:    relSlash,
					Line:    idx + 1,
					Column:  loc[0] + 1,
					EndCol:  loc[1] + 1,
					Preview: strings.TrimSpace(line),
				})
				if len(matches) >= 500 {
					return filepath.SkipAll
				}
			}
		}
		return nil
	})
	return matches, nil
}

// ReplaceAll performs workspace-wide search and replace across matching files.
func (m *Manager) ReplaceAll(opts SearchOptions) (int, int, error) {
	if opts.Query == "" {
		return 0, 0, nil
	}
	re, err := compileSearchRegex(opts)
	if err != nil {
		return 0, 0, err
	}

	filesChanged := 0
	replacements := 0
	_ = filepath.Walk(m.RootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		rel, rErr := filepath.Rel(m.RootDir, path)
		if rErr != nil || rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if info.IsDir() {
			if relSlash == ".git" || relSlash == "build" || relSlash == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if info.Size() > 2*1024*1024 {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		if IsKnownBinaryExt(ext) || ext == ".pdf" || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp" || ext == ".ico" {
			return nil
		}
		if opts.IncludeGlob != "" && !matchSimpleGlob(opts.IncludeGlob, relSlash) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || isBinaryBuffer(data) {
			return nil
		}
		orig := string(data)
		found := re.FindAllStringIndex(orig, -1)
		if len(found) == 0 {
			return nil
		}
		var updated string
		if opts.IsRegex {
			updated = re.ReplaceAllString(orig, opts.Replacement)
		} else {
			updated = re.ReplaceAllLiteralString(orig, opts.Replacement)
		}
		if updated != orig {
			if err := os.WriteFile(path, []byte(updated), 0644); err == nil {
				filesChanged++
				replacements += len(found)
			}
		}
		return nil
	})
	if filesChanged > 0 {
		m.InvalidateSourceCache()
	}
	return filesChanged, replacements, nil
}

func compileSearchRegex(opts SearchOptions) (*regexp.Regexp, error) {
	pattern := opts.Query
	if !opts.IsRegex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if !opts.CaseSensitive {
		pattern = "(?i)" + pattern
	}
	return regexp.Compile(pattern)
}

func matchSimpleGlob(glob, relSlash string) bool {
	glob = strings.TrimSpace(glob)
	if strings.HasPrefix(glob, "*.") {
		return strings.HasSuffix(relSlash, strings.TrimPrefix(glob, "*"))
	}
	return strings.Contains(relSlash, glob)
}

func isBinaryBuffer(b []byte) bool {
	n := len(b)
	if n > 512 {
		n = 512
	}
	for i := 0; i < n; i++ {
		if b[i] == 0 {
			return true
		}
	}
	return false
}
