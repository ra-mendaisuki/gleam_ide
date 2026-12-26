package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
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
	RootDir string
}

func NewManager(rootDir string) (*Manager, error) {
	abs, err := filepath.Abs(rootDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, err
	}
	return &Manager{RootDir: abs}, nil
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

// LoadGleamSources reads all .gleam files under src/ and test/ (plus installed packages under build/packages/*/src/)
// and tracks all workspace files.
func (m *Manager) LoadGleamSources(unsavedBuffers map[string]string) (map[string]string, map[string]bool) {
	gleamFiles := map[string]string{}
	allFiles := map[string]bool{}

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
			if relSlash == ".git" || relSlash == "node_modules" {
				return filepath.SkipDir
			}
			if relSlash == "build" {
				return nil
			}
			if strings.HasPrefix(relSlash, "build/") && relSlash != "build/packages" && !strings.HasPrefix(relSlash, "build/packages/") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasPrefix(relSlash, "build/") {
			allFiles[relSlash] = true
		}
		if strings.HasSuffix(relSlash, ".gleam") {
			if strings.HasPrefix(relSlash, "src/") || strings.HasPrefix(relSlash, "test/") {
				if data, err := os.ReadFile(path); err == nil {
					gleamFiles[relSlash] = string(data)
				}
			} else if strings.HasPrefix(relSlash, "build/packages/") && strings.Contains(relSlash, "/src/") {
				if data, err := os.ReadFile(path); err == nil {
					gleamFiles[relSlash] = string(data)
				}
			}
		}
		return nil
	})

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
	return os.WriteFile(full, []byte(content), 0644)
}

func (m *Manager) CreateFolder(rel string) error {
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	return os.MkdirAll(full, 0755)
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
	return os.Rename(src, dst)
}

func (m *Manager) Delete(rel string) error {
	if rel == "" || rel == "." || rel == "/" {
		return fmt.Errorf("refusing to delete workspace root")
	}
	full, err := m.SafePath(rel)
	if err != nil {
		return err
	}
	return os.RemoveAll(full)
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
