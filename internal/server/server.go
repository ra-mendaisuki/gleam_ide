package server

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gleam-ide/internal/gleam"
	"gleam-ide/internal/langsupport"
	"gleam-ide/internal/procutil"
	"gleam-ide/internal/toolchain"
	"gleam-ide/internal/workspace"
)

//go:embed web/*
var embeddedWeb embed.FS

// IDESettings stores user preferences configurable in the Settings modal.
type IDESettings struct {
	Theme        string                `json:"theme"` // "lucy-dark", "one-dark", "catppuccin", "github-light"
	FontSize     int                   `json:"fontSize"`
	TabSize      int                   `json:"tabSize"`
	FormatOnSave bool                  `json:"formatOnSave"`
	AutoSave     bool                  `json:"autoSave"`
	Minimap      bool                  `json:"minimap"`
	WordWrap     bool                  `json:"wordWrap"`
	IncludeBuild bool                  `json:"includeBuild"`
	CustomPaths  toolchain.CustomPaths `json:"customPaths"`
}

// CompiledPreview holds live generated JavaScript (.mjs/.d.ts) and Erlang (.erl/.app) code for the active editor tab.
type CompiledPreview struct {
	ModuleName string `json:"moduleName"`
	JavaScript string `json:"javascript"`
	TypeScript string `json:"typescript"`
	Erlang     string `json:"erlang"`
	ErlangApp  string `json:"erlangApp"`
}

// DesktopHooks connects the IDE backend to native OS desktop window & dialog capabilities.
type DesktopHooks struct {
	IsNativeDesktop  bool
	PickFolder       func(initialDir string) (string, error)
	RevealInExplorer func(absPath string) error
	SetWindowTitle   func(title string)
	ToggleFullscreen func() bool
	QuitApp          func()
}

// IDEServer coordinates workspace state, Gleam semantic analysis, dual-target execution, debugging, REPL, and Git.
type IDEServer struct {
	mu            sync.Mutex
	ws            *workspace.Manager
	IDEBaseDir    string
	tc            *toolchain.Manager
	repl          *gleam.REPLSession
	settings      IDESettings
	debugSessions map[string]*gleam.DebugController
	termCwd       string
	Desktop       DesktopHooks
	mux           *http.ServeMux
}

// ResolveIDEBaseDir returns the directory where the Gleam Studio IDE executable is stored.
// During `go test` or temporary `go run` builds in OS temp folders, it falls back to the current working directory.
func ResolveIDEBaseDir() string {
	cwd, _ := os.Getwd()
	exePath, err := os.Executable()
	if err == nil && exePath != "" {
		if realPath, e := filepath.EvalSymlinks(exePath); e == nil && realPath != "" {
			exePath = realPath
		}
		lowerExe := strings.ToLower(exePath)
		lowerTmp := strings.ToLower(filepath.Clean(os.TempDir()))
		isTempBuild := strings.HasSuffix(lowerExe, ".test.exe") ||
			strings.HasSuffix(lowerExe, ".test") ||
			strings.Contains(lowerExe, string(filepath.Separator)+"go-build") ||
			(lowerTmp != "" && strings.HasPrefix(lowerExe, lowerTmp))
		if !isTempBuild {
			return filepath.Clean(filepath.Dir(exePath))
		}
	}
	if cwd != "" {
		return filepath.Clean(cwd)
	}
	return "."
}

// NewIDEServer initializes the IDE backend for workspaceDir.
func NewIDEServer(workspaceDir string) (*IDEServer, error) {
	ws, err := workspace.NewManager(workspaceDir)
	if err != nil {
		return nil, err
	}
	if err := workspace.EnsureDemoProject(ws.RootDir); err != nil {
		return nil, err
	}

	ideBaseDir := ResolveIDEBaseDir()
	tc := toolchain.NewManager()
	tc.WorkspaceDir = ws.RootDir
	s := &IDEServer{
		ws:         ws,
		IDEBaseDir: ideBaseDir,
		tc:         tc,
		repl: gleam.NewREPLSession(),
		settings: IDESettings{
			Theme:        "vscode-dark",
			FontSize:     14,
			TabSize:      2,
			FormatOnSave: true,
			AutoSave:     false,
			Minimap:      true,
			WordWrap:     false,
			IncludeBuild: false,
		},
		debugSessions: map[string]*gleam.DebugController{},
		termCwd:       ws.RootDir,
		mux:           http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

func (s *IDEServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *IDEServer) loadConfigLocked() toolchain.GleamConfig {
	raw, err := s.ws.ReadGleamTomlCached()
	if err != nil {
		return toolchain.GleamConfig{
			Name:                   filepath.Base(s.ws.RootDir),
			Version:                "0.1.0",
			Target:                 gleam.TargetBeam,
			JSRuntime:              "nodejs",
			TypeScriptDeclarations: true,
			Dependencies:           map[string]string{},
			DevDependencies:        map[string]string{},
		}
	}
	return toolchain.ParseGleamToml(raw)
}

func (s *IDEServer) analyzeLocked(unsaved map[string]string, targetOverride string) (*gleam.ProjectAnalysis, toolchain.GleamConfig) {
	cfg := s.loadConfigLocked()
	if rawToml, ok := unsaved["gleam.toml"]; ok {
		cfg = toolchain.ParseGleamToml(rawToml)
	}
	target := cfg.Target
	if targetOverride != "" {
		target = gleam.NormalizeTarget(targetOverride)
	}
	gleamFiles, allFiles := s.ws.LoadGleamSources(unsaved)
	pa := gleam.AnalyzeWorkspace(gleamFiles, allFiles, target)
	return pa, cfg
}

func (s *IDEServer) buildPreview(pa *gleam.ProjectAnalysis, cfg toolchain.GleamConfig, activeFile string) *CompiledPreview {
	if !strings.HasSuffix(activeFile, ".gleam") {
		return nil
	}
	modName := gleam.ModuleNameFromPath(activeFile)
	mod := pa.Modules[modName]
	if mod == nil {
		return nil
	}
	mjs, dts := gleam.CompileModuleToJS(mod, pa, cfg.Name)
	erl := gleam.CompileModuleToErlang(mod, pa, cfg.Name)
	return &CompiledPreview{
		ModuleName: modName,
		JavaScript: mjs,
		TypeScript: dts,
		Erlang:     erl,
		ErlangApp:  fmt.Sprintf("{application, %s, [{vsn, %q}, {modules, ['%s']}]}.", cfg.Name, cfg.Version, gleam.ErlModuleName(modName)),
	}
}

func (s *IDEServer) registerRoutes() {
	// Static Embedded Frontend
	webSub, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(webSub))
	s.mux.Handle("/", fileServer)

	// Bootstrap & Target Switching
	s.mux.HandleFunc("/api/state", s.handleState)
	s.mux.HandleFunc("/api/target", s.handleSwitchTarget)
	s.mux.HandleFunc("/api/settings", s.handleSettings)
	s.mux.HandleFunc("/api/project/new", s.handleNewProject)
	s.mux.HandleFunc("/api/workspace/open", s.handleOpenWorkspace)
	s.mux.HandleFunc("/api/workspace/browse", s.handleBrowseDirectories)

	// File Explorer CRUD + Binary / Hex / Raw Stream (PDF & Images)
	s.mux.HandleFunc("/api/files/tree", s.handleFileTree)
	s.mux.HandleFunc("/api/files/read", s.handleFileRead)
	s.mux.HandleFunc("/api/files/raw", s.handleFileRaw)
	s.mux.HandleFunc("/api/files/hex", s.handleFileHex)
	s.mux.HandleFunc("/api/files/hex-patch", s.handleFileHexPatch)
	s.mux.HandleFunc("/api/files/write", s.handleFileWrite)
	s.mux.HandleFunc("/api/files/mkdir", s.handleFileMkdir)
	s.mux.HandleFunc("/api/files/rename", s.handleFileRename)
	s.mux.HandleFunc("/api/files/duplicate", s.handleFileDuplicate)
	s.mux.HandleFunc("/api/files/delete", s.handleFileDelete)

	// Language Intelligence & Live Target Output Preview (Gleam + JavaScript + Erlang)
	s.mux.HandleFunc("/api/intel/analyze", s.handleAnalyze)
	s.mux.HandleFunc("/api/lang/analyze", s.handleLangAnalyze)
	s.mux.HandleFunc("/api/intel/hover", s.handleHover)
	s.mux.HandleFunc("/api/intel/complete", s.handleComplete)
	s.mux.HandleFunc("/api/intel/definition", s.handleDefinition)
	s.mux.HandleFunc("/api/intel/references", s.handleReferences)
	s.mux.HandleFunc("/api/intel/rename", s.handleRenameSymbol)
	s.mux.HandleFunc("/api/intel/format", s.handleFormat)
	s.mux.HandleFunc("/api/intel/symbols", s.handleSymbols)

	// Build, Run & Test
	s.mux.HandleFunc("/api/build", s.handleBuild)
	s.mux.HandleFunc("/api/run", s.handleRun)
	s.mux.HandleFunc("/api/test", s.handleTest)

	// Interactive Step Debugger
	s.mux.HandleFunc("/api/debug/start", s.handleDebugStart)
	s.mux.HandleFunc("/api/debug/step", s.handleDebugStep)
	s.mux.HandleFunc("/api/debug/breakpoints", s.handleDebugBreakpoints)
	s.mux.HandleFunc("/api/debug/eval", s.handleDebugEval)

	// Interactive Gleam REPL & Integrated Shell Terminal
	s.mux.HandleFunc("/api/repl/eval", s.handleREPLEval)
	s.mux.HandleFunc("/api/terminal/exec", s.handleTerminalExec)

	// Search & Replace
	s.mux.HandleFunc("/api/search", s.handleSearch)
	s.mux.HandleFunc("/api/search/replace", s.handleSearchReplace)

	// Git Source Control, History, Branches, Remotes & Network Sync
	s.mux.HandleFunc("/api/git/status", s.handleGitStatus)
	s.mux.HandleFunc("/api/git/init", s.handleGitInit)
	s.mux.HandleFunc("/api/git/config", s.handleGitConfig)
	s.mux.HandleFunc("/api/git/clone", s.handleGitClone)
	s.mux.HandleFunc("/api/git/stage", s.handleGitStage)
	s.mux.HandleFunc("/api/git/unstage", s.handleGitUnstage)
	s.mux.HandleFunc("/api/git/discard", s.handleGitDiscard)
	s.mux.HandleFunc("/api/git/diff", s.handleGitDiff)
	s.mux.HandleFunc("/api/git/commit", s.handleGitCommit)
	s.mux.HandleFunc("/api/git/revert", s.handleGitRevert)
	s.mux.HandleFunc("/api/git/log", s.handleGitLog)
	s.mux.HandleFunc("/api/git/show", s.handleGitShow)
	s.mux.HandleFunc("/api/git/commit-diff", s.handleGitCommitDiff)
	s.mux.HandleFunc("/api/git/file-at", s.handleGitFileAt)
	s.mux.HandleFunc("/api/git/checkout", s.handleGitCheckout)
	s.mux.HandleFunc("/api/git/branch", s.handleGitBranchOp)
	s.mux.HandleFunc("/api/git/remote", s.handleGitRemoteOp)
	s.mux.HandleFunc("/api/git/fetch", s.handleGitFetch)
	s.mux.HandleFunc("/api/git/pull", s.handleGitPull)
	s.mux.HandleFunc("/api/git/push", s.handleGitPush)
	s.mux.HandleFunc("/api/git/stash", s.handleGitStash)
	s.mux.HandleFunc("/api/git/tag", s.handleGitTag)

	// Hex Package Manager
	s.mux.HandleFunc("/api/packages/catalog", s.handlePackageCatalog)
	s.mux.HandleFunc("/api/packages/update", s.handlePackageUpdate)
	s.mux.HandleFunc("/api/packages/sync", s.handlePackageSync)

	// Native Desktop Window & OS Shell Integration
	s.mux.HandleFunc("/api/desktop/pick-folder", s.handleDesktopPickFolder)
	s.mux.HandleFunc("/api/desktop/reveal", s.handleDesktopReveal)
	s.mux.HandleFunc("/api/desktop/window", s.handleDesktopWindow)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func (s *IDEServer) handleState(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var (
		pa    *gleam.ProjectAnalysis
		cfg   toolchain.GleamConfig
		gitSt workspace.GitStatus
		tools toolchain.ToolStatus
		wg    sync.WaitGroup
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		pa, cfg = s.analyzeLocked(nil, "")
	}()
	go func() {
		defer wg.Done()
		gitSt = s.ws.GetGitStatus()
	}()
	go func() {
		defer wg.Done()
		tools = s.tc.Detect()
	}()
	wg.Wait()

	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	tests := gleam.DiscoverTests(pa)

	entryFile := "src/" + cfg.Name + ".gleam"
	if _, ok := pa.FileSources[entryFile]; !ok {
		entryFile = ""
		var srcFiles []string
		for f := range pa.FileSources {
			srcFiles = append(srcFiles, f)
		}
		sort.Strings(srcFiles)
		for _, f := range srcFiles {
			if strings.HasPrefix(f, "src/") {
				entryFile = f
				break
			}
		}
		if entryFile == "" && len(srcFiles) > 0 {
			entryFile = srcFiles[0]
		}
		if entryFile == "" && tree != nil {
			for _, preferred := range []string{"gleam.toml", "README.md", "README.txt"} {
				for _, ch := range tree.Children {
					if !ch.IsDir && strings.EqualFold(ch.Name, preferred) {
						entryFile = ch.Path
						break
					}
				}
				if entryFile != "" {
					break
				}
			}
			if entryFile == "" {
				for _, ch := range tree.Children {
					if !ch.IsDir {
						entryFile = ch.Path
						break
					}
				}
			}
		}
	}

	ideBase := s.IDEBaseDir
	if ideBase == "" {
		ideBase = ResolveIDEBaseDir()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"workspaceDir":    s.ws.RootDir,
		"ideBaseDir":      ideBase,
		"siblingDirs":     listQuickDirectories(ideBase),
		"isNativeDesktop": s.Desktop.IsNativeDesktop,
		"config":          cfg,
		"toolchain":       tools,
		"tree":            tree,
		"git":             gitSt,
		"diagnostics":     pa.AllDiags,
		"symbolsByModule": pa.SymbolsByMod,
		"targetSummary":   pa.TargetSummary,
		"tests":           tests,
		"settings":        s.settings,
		"defaultFile":     entryFile,
		"preview":         s.buildPreview(pa, cfg, entryFile),
	})
}

func (s *IDEServer) handleSwitchTarget(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target                 string            `json:"target"`
		JSRuntime              string            `json:"jsRuntime"`
		TypeScriptDeclarations *bool             `json:"typescriptDeclarations"`
		ActiveFile             string            `json:"activeFile"`
		Unsaved                map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rawToml, err := s.ws.ReadFile("gleam.toml")
	if err != nil {
		rawToml = fmt.Sprintf("name = %q\nversion = \"0.1.0\"\n", filepath.Base(s.ws.RootDir))
	}
	curCfg := toolchain.ParseGleamToml(rawToml)

	newTarget := gleam.NormalizeTarget(req.Target)
	jsRuntime := req.JSRuntime
	if jsRuntime == "" {
		jsRuntime = curCfg.JSRuntime
	}
	tsDecls := curCfg.TypeScriptDeclarations
	if req.TypeScriptDeclarations != nil {
		tsDecls = *req.TypeScriptDeclarations
	}

	updatedToml := toolchain.UpdateGleamTomlTarget(rawToml, newTarget, jsRuntime, tsDecls)
	if err := s.ws.WriteFile("gleam.toml", updatedToml); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	delete(req.Unsaved, "gleam.toml")

	pa, cfg := s.analyzeLocked(req.Unsaved, string(newTarget))
	writeJSON(w, http.StatusOK, map[string]any{
		"config":          cfg,
		"gleamToml":       updatedToml,
		"diagnostics":     pa.AllDiags,
		"targetSummary":   pa.TargetSummary,
		"symbolsByModule": pa.SymbolsByMod,
		"tests":           gleam.DiscoverTests(pa),
		"preview":         s.buildPreview(pa, cfg, req.ActiveFile),
	})
}

func (s *IDEServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		st := s.settings
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, st)
		return
	}
	var next IDESettings
	if err := decodeJSON(r, &next); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	s.settings = next
	s.tc.Custom = next.CustomPaths
	s.tc.InvalidateCache()
	tools := s.tc.Detect()
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":  next,
		"toolchain": tools,
	})
}

func (s *IDEServer) handleNewProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Template string `json:"template"`
		Parent   string `json:"parent"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	name := sanitizePkgName(req.Name)
	if name == "" {
		name = "gleam_app"
	}

	s.mu.Lock()
	parentDir := s.IDEBaseDir
	if parentDir == "" {
		parentDir = filepath.Dir(s.ws.RootDir)
	}
	if strings.TrimSpace(req.Parent) != "" {
		parentDir = strings.TrimSpace(req.Parent)
	}
	targetDir := filepath.Join(parentDir, name)
	if err := workspace.ScaffoldProject(targetDir, name, req.Template); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	newWS, err := workspace.NewManager(targetDir)
	if err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.ws = newWS
	s.tc.WorkspaceDir = newWS.RootDir
	s.termCwd = newWS.RootDir
	s.repl.Reset()
	s.mu.Unlock()

	s.handleState(w, r)
}

func (s *IDEServer) handleOpenWorkspace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	targetPath := strings.TrimSpace(req.Path)
	if targetPath == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("フォルダーパスが指定されていません"))
		return
	}
	absTarget, err := filepath.Abs(targetPath)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	info, statErr := os.Stat(absTarget)
	if statErr != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("指定されたフォルダーが存在しません: %s", absTarget))
		return
	}
	if !info.IsDir() {
		absTarget = filepath.Dir(absTarget)
	}

	newWS, err := workspace.NewManager(absTarget)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Only seed demo files if explicitly opening the built-in demo_project directory
	if strings.EqualFold(filepath.Base(newWS.RootDir), "demo_project") {
		_ = workspace.EnsureDemoProject(newWS.RootDir)
	}

	s.mu.Lock()
	s.ws = newWS
	s.tc.WorkspaceDir = newWS.RootDir
	s.tc.InvalidateCache()
	s.termCwd = newWS.RootDir
	s.repl.Reset()
	s.mu.Unlock()

	s.handleState(w, r)
}

type directoryBrowseEntry struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	HasGleamToml bool   `json:"hasGleamToml"`
	HasGit       bool   `json:"hasGit"`
}

func listQuickDirectories(baseDir string) []directoryBrowseEntry {
	out := []directoryBrowseEntry{}
	if baseDir == "" {
		return out
	}
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") || name == "node_modules" || name == "build" {
			continue
		}
		full := filepath.Join(baseDir, name)
		_, errToml := os.Stat(filepath.Join(full, "gleam.toml"))
		_, errGit := os.Stat(filepath.Join(full, ".git"))
		out = append(out, directoryBrowseEntry{
			Name:         name,
			Path:         full,
			HasGleamToml: errToml == nil,
			HasGit:       errGit == nil,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HasGleamToml != out[j].HasGleamToml {
			return out[i].HasGleamToml
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func listAvailableRoots() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var drives []string
	for c := 'A'; c <= 'Z'; c++ {
		root := fmt.Sprintf("%c:\\", c)
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			drives = append(drives, root)
		}
	}
	return drives
}

func (s *IDEServer) handleBrowseDirectories(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path  string `json:"path"`
		Mkdir string `json:"mkdir"`
	}
	if r.Method == http.MethodPost {
		_ = decodeJSON(r, &req)
	} else {
		req.Path = r.URL.Query().Get("path")
	}

	s.mu.Lock()
	ideBase := s.IDEBaseDir
	curWS := s.ws.RootDir
	s.mu.Unlock()
	if ideBase == "" {
		ideBase = ResolveIDEBaseDir()
	}

	target := strings.TrimSpace(req.Path)
	if target == "" {
		target = ideBase
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	info, err := os.Stat(absTarget)
	if err != nil || !info.IsDir() {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("ディレクトリを開けません: %s", absTarget))
		return
	}

	if newFolder := strings.TrimSpace(req.Mkdir); newFolder != "" {
		cleanLeaf := filepath.Base(filepath.Clean(newFolder))
		if cleanLeaf != "." && cleanLeaf != ".." && cleanLeaf != "" {
			created := filepath.Join(absTarget, cleanLeaf)
			if mkErr := os.MkdirAll(created, 0755); mkErr != nil {
				writeErr(w, http.StatusBadRequest, mkErr)
				return
			}
			absTarget = created
		}
	}

	entries, err := os.ReadDir(absTarget)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	dirs := make([]directoryBrowseEntry, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "$RECYCLE.BIN" || name == "System Volume Information" {
			continue
		}
		full := filepath.Join(absTarget, name)
		_, errToml := os.Stat(filepath.Join(full, "gleam.toml"))
		_, errGit := os.Stat(filepath.Join(full, ".git"))
		dirs = append(dirs, directoryBrowseEntry{
			Name:         name,
			Path:         full,
			HasGleamToml: errToml == nil,
			HasGit:       errGit == nil,
		})
	}
	sort.Slice(dirs, func(i, j int) bool {
		if dirs[i].HasGleamToml != dirs[j].HasGleamToml {
			return dirs[i].HasGleamToml
		}
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})

	parent := filepath.Dir(absTarget)
	if parent == absTarget {
		parent = ""
	}
	_, curHasToml := os.Stat(filepath.Join(absTarget, "gleam.toml"))
	_, curHasGit := os.Stat(filepath.Join(absTarget, ".git"))

	writeJSON(w, http.StatusOK, map[string]any{
		"currentDir":   absTarget,
		"parentDir":    parent,
		"ideBaseDir":   ideBase,
		"workspaceDir": curWS,
		"hasGleamToml": curHasToml == nil,
		"hasGit":       curHasGit == nil,
		"directories":  dirs,
		"roots":        listAvailableRoots(),
	})
}

func (s *IDEServer) handleFileTree(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inc := s.settings.IncludeBuild || r.URL.Query().Get("includeBuild") == "true"
	gitSt := s.ws.GetGitStatus()
	tree, err := s.ws.Tree(inc, gitSt.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": tree, "git": gitSt})
}

func (s *IDEServer) handleFileRead(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	s.mu.Lock()
	res, err := s.ws.InspectAndReadFile(path)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *IDEServer) handleFileRaw(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	s.mu.Lock()
	full, err := s.ws.SafePath(path)
	s.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f, err := os.Open(full)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.Error(w, "not a file", http.StatusNotFound)
		return
	}
	ext := strings.ToLower(filepath.Ext(info.Name()))
	if ext == ".pdf" {
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", "inline")
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (s *IDEServer) handleFileHex(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	length, _ := strconv.Atoi(r.URL.Query().Get("length"))

	s.mu.Lock()
	slice, err := s.ws.ReadHexSlice(path, offset, length)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, slice)
}

func (s *IDEServer) handleFileHexPatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string                   `json:"path"`
		Patches []workspace.HexBytePatch `json:"patches"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	err := s.ws.ApplyHexPatches(req.Path, req.Patches)
	var updatedMeta *workspace.FileReadResult
	if err == nil {
		updatedMeta, _ = s.ws.InspectAndReadFile(req.Path)
	}
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"meta": updatedMeta,
	})
}

func (s *IDEServer) handleFileWrite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path         string `json:"path"`
		Content      string `json:"content"`
		FormatOnSave *bool  `json:"formatOnSave"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	content := req.Content
	doFormat := s.settings.FormatOnSave
	if req.FormatOnSave != nil {
		doFormat = *req.FormatOnSave
	}
	if doFormat && strings.HasSuffix(req.Path, ".gleam") {
		if formatted, err := gleam.FormatSource(content); err == nil {
			content = formatted
		}
	}

	if err := s.ws.WriteFile(req.Path, content); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.ws.InvalidateGitStatusCache()

	pa, cfg := s.analyzeLocked(nil, "")
	gitSt := s.ws.GetGitStatusContext(r.Context())
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)

	writeJSON(w, http.StatusOK, map[string]any{
		"path":            filepath.ToSlash(req.Path),
		"content":         content,
		"config":          cfg,
		"tree":            tree,
		"git":             gitSt,
		"diagnostics":     pa.AllDiags,
		"targetSummary":   pa.TargetSummary,
		"symbolsByModule": pa.SymbolsByMod,
		"tests":           gleam.DiscoverTests(pa),
		"preview":         s.buildPreview(pa, cfg, req.Path),
	})
}

func (s *IDEServer) handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	err := s.ws.CreateFolder(req.Path)
	gitSt := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": tree})
}

func (s *IDEServer) handleFileRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OldPath string `json:"oldPath"`
		NewPath string `json:"newPath"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	err := s.ws.Rename(req.OldPath, req.NewPath)
	s.ws.InvalidateGitStatusCache()
	gitSt := s.ws.GetGitStatusContext(r.Context())
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tree": tree})
}

func (s *IDEServer) handleFileDuplicate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dupPath, err := s.ws.DuplicateFile(req.Path)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	s.ws.InvalidateGitStatusCache()
	gitSt := s.ws.GetGitStatusContext(r.Context())
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	writeJSON(w, http.StatusOK, map[string]any{"path": filepath.ToSlash(dupPath), "tree": tree})
}

func (s *IDEServer) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	err := s.ws.Delete(req.Path)
	s.ws.InvalidateGitStatusCache()
	pa, _ := s.analyzeLocked(nil, "")
	gitSt := s.ws.GetGitStatusContext(r.Context())
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tree":          tree,
		"diagnostics":   pa.AllDiags,
		"targetSummary": pa.TargetSummary,
	})
}

func filterProjectSymbols(pa *gleam.ProjectAnalysis) map[string][]gleam.SymbolInfo {
	if pa == nil {
		return nil
	}
	filtered := make(map[string][]gleam.SymbolInfo, len(pa.Modules))
	for modName, syms := range pa.SymbolsByMod {
		if mod := pa.Modules[modName]; mod != nil && strings.HasPrefix(mod.File, "build/packages/") {
			continue
		}
		filtered[modName] = syms
	}
	return filtered
}

func (s *IDEServer) handleAnalyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ActiveFile     string            `json:"activeFile"`
		Target         string            `json:"target"`
		IncludePreview *bool             `json:"includePreview"`
		Unsaved        map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	wantPreview := req.IncludePreview == nil || *req.IncludePreview

	s.mu.Lock()
	pa, cfg := s.analyzeLocked(req.Unsaved, req.Target)
	var preview *CompiledPreview
	if wantPreview {
		preview = s.buildPreview(pa, cfg, req.ActiveFile)
	}
	modName := gleam.ModuleNameFromPath(req.ActiveFile)
	outline := pa.SymbolsByMod[modName]
	projSymbols := filterProjectSymbols(pa)
	tests := gleam.DiscoverTests(pa)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"target":          pa.Target,
		"diagnostics":     pa.AllDiags,
		"fileDiagnostics": pa.Diagnostics[filepath.ToSlash(req.ActiveFile)],
		"outline":         outline,
		"symbolsByModule": projSymbols,
		"targetSummary":   pa.TargetSummary,
		"tests":           tests,
		"preview":         preview,
	})
}

func (s *IDEServer) handleLangAnalyze(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string            `json:"path"`
		Content  string            `json:"content"`
		FastLive bool              `json:"fastLive"`
		Unsaved  map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(req.Path), "./"))
	lower := strings.ToLower(rel)

	s.mu.Lock()
	ws := s.ws
	pa, _ := s.analyzeLocked(req.Unsaved, "")
	nodeBin := ""
	erlcBin := ""
	if !req.FastLive {
		nodeBin = s.tc.ResolveNode()
		erlcBin = s.tc.ResolveErlc()
	}
	s.mu.Unlock()

	src := req.Content
	if src == "" && req.Unsaved != nil {
		if u, ok := req.Unsaved[rel]; ok {
			src = u
		}
	}
	if src == "" && rel != "" {
		if diskSrc, err := ws.ReadFile(rel); err == nil {
			src = diskSrc
		}
	}

	var result langsupport.FileAnalysis
	switch {
	case strings.HasSuffix(lower, ".erl") || strings.HasSuffix(lower, ".hrl") || strings.HasSuffix(lower, ".app") || strings.HasSuffix(lower, ".app.src"):
		result = langsupport.AnalyzeErlang(rel, src, pa, erlcBin)
	case strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".mjs") || strings.HasSuffix(lower, ".cjs") || strings.HasSuffix(lower, ".ts") || strings.HasSuffix(lower, ".tsx"):
		result = langsupport.AnalyzeJavaScript(rel, src, pa, nodeBin)
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unsupported language analysis path: %s", rel))
		return
	}

	writeJSON(w, http.StatusOK, result)
}

func (s *IDEServer) handleHover(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string            `json:"file"`
		Line    int               `json:"line"`
		Col     int               `json:"col"`
		Target  string            `json:"target"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	pa, _ := s.analyzeLocked(req.Unsaved, req.Target)
	hover := pa.Hover(req.File, req.Line, req.Col)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"hover": hover})
}

func (s *IDEServer) handleComplete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string            `json:"file"`
		Line    int               `json:"line"`
		Col     int               `json:"col"`
		Target  string            `json:"target"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	pa, _ := s.analyzeLocked(req.Unsaved, req.Target)
	items := pa.Complete(req.File, req.Line, req.Col)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *IDEServer) handleDefinition(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string            `json:"file"`
		Line    int               `json:"line"`
		Col     int               `json:"col"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	pa, _ := s.analyzeLocked(req.Unsaved, "")
	loc := pa.Definition(req.File, req.Line, req.Col)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"location": loc})
}

func (s *IDEServer) handleReferences(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string            `json:"file"`
		Line    int               `json:"line"`
		Col     int               `json:"col"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	pa, _ := s.analyzeLocked(req.Unsaved, "")
	locs := pa.References(req.File, req.Line, req.Col)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"locations": locs})
}

func (s *IDEServer) handleRenameSymbol(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string            `json:"file"`
		Line    int               `json:"line"`
		Col     int               `json:"col"`
		NewName string            `json:"newName"`
		Apply   bool              `json:"apply"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	pa, _ := s.analyzeLocked(req.Unsaved, "")
	edits, err := pa.Rename(req.File, req.Line, req.Col, req.NewName)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	updatedFiles := map[string]string{}
	if req.Apply {
		byFile := map[string][]gleam.TextEdit{}
		for _, ed := range edits {
			byFile[ed.File] = append(byFile[ed.File], ed)
		}
		for file, fileEdits := range byFile {
			src := pa.FileSources[file]
			newSrc := applyTextEdits(src, fileEdits)
			_ = s.ws.WriteFile(file, newSrc)
			updatedFiles[file] = newSrc
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"edits":        edits,
		"updatedFiles": updatedFiles,
	})
}

func applyTextEdits(src string, edits []gleam.TextEdit) string {
	lines := strings.Split(src, "\n")
	// Apply from bottom to top, right to left so offsets stay valid
	for i := len(edits) - 1; i >= 0; i-- {
		ed := edits[i]
		ln := ed.Span.Start.Line - 1
		if ln < 0 || ln >= len(lines) || ed.Span.Start.Line != ed.Span.End.Line {
			continue
		}
		row := lines[ln]
		c1 := ed.Span.Start.Column - 1
		c2 := ed.Span.End.Column - 1
		if c1 >= 0 && c2 <= len(row) && c1 <= c2 {
			lines[ln] = row[:c1] + ed.Replacement + row[c2:]
		}
	}
	return strings.Join(lines, "\n")
}

func (s *IDEServer) handleFormat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path    string            `json:"path"`
		Content string            `json:"content"`
		Save    bool              `json:"save"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	formatted := req.Content
	var fmtErr error
	lowerPath := strings.ToLower(req.Path)

	s.mu.Lock()
	gleamBin := s.tc.ResolveGleam()
	s.mu.Unlock()

	if strings.HasSuffix(lowerPath, ".json") || strings.HasSuffix(lowerPath, ".webmanifest") {
		var prettyBuf bytes.Buffer
		if err := json.Indent(&prettyBuf, []byte(req.Content), "", "  "); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("JSON 構文エラーのため整形できません: %v", err))
			return
		}
		formatted = prettyBuf.String() + "\n"
	} else if strings.HasSuffix(lowerPath, ".js") || strings.HasSuffix(lowerPath, ".mjs") || strings.HasSuffix(lowerPath, ".cjs") || strings.HasSuffix(lowerPath, ".ts") {
		formatted = langsupport.FormatJavaScript(req.Content)
	} else if strings.HasSuffix(lowerPath, ".erl") || strings.HasSuffix(lowerPath, ".hrl") {
		formatted = langsupport.FormatErlang(req.Content)
	} else if gleamBin != "" && strings.HasSuffix(lowerPath, ".gleam") {
		// Prefer external `gleam format --stdin` if installed, otherwise built-in AST formatter
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, gleamBin, "format", "--stdin")
		procutil.HideWindow(cmd)
		cmd.Stdin = strings.NewReader(req.Content)
		var outBuf bytes.Buffer
		cmd.Stdout = &outBuf
		if err := cmd.Run(); err == nil && outBuf.Len() > 0 {
			formatted = outBuf.String()
		} else {
			formatted, fmtErr = gleam.FormatSource(req.Content)
		}
	} else if strings.HasSuffix(lowerPath, ".gleam") || lowerPath == "" {
		formatted, fmtErr = gleam.FormatSource(req.Content)
	}

	errStr := ""
	if fmtErr != nil {
		errStr = fmtErr.Error()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	saved := false
	if req.Save && req.Path != "" && fmtErr == nil {
		if err := s.ws.WriteFile(req.Path, formatted); err == nil {
			saved = true
			s.ws.InvalidateGitStatusCache()
			if req.Unsaved != nil {
				delete(req.Unsaved, req.Path)
			}
		}
	} else if req.Path != "" {
		if req.Unsaved == nil {
			req.Unsaved = map[string]string{}
		}
		req.Unsaved[req.Path] = formatted
	}

	pa, cfg := s.analyzeLocked(req.Unsaved, "")
	gitSt := s.ws.GetGitStatusContext(r.Context())
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, gitSt.FileStatusMap)
	modName := gleam.ModuleNameFromPath(req.Path)

	writeJSON(w, http.StatusOK, map[string]any{
		"path":            filepath.ToSlash(req.Path),
		"formatted":       formatted,
		"saved":           saved,
		"warning":         errStr,
		"tree":            tree,
		"git":             gitSt,
		"diagnostics":     pa.AllDiags,
		"outline":         pa.SymbolsByMod[modName],
		"symbolsByModule": pa.SymbolsByMod,
		"targetSummary":   pa.TargetSummary,
		"tests":           gleam.DiscoverTests(pa),
		"preview":         s.buildPreview(pa, cfg, req.Path),
	})
}

func (s *IDEServer) handleSymbols(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	s.mu.Lock()
	pa, _ := s.analyzeLocked(nil, "")
	syms := pa.WorkspaceSymbols(q)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"symbols": syms})
}

func (s *IDEServer) handleBuild(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target  string            `json:"target"`
		Unsaved map[string]string `json:"unsaved"`
	}
	_ = decodeJSON(r, &req)

	s.mu.Lock()
	pa, cfg := s.analyzeLocked(req.Unsaved, req.Target)
	out := s.tc.Build(s.ws.RootDir, cfg, pa, pa.Target)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, out)
}

func (s *IDEServer) ensureExtraGleamFileInMapLocked(unsaved map[string]string, filePath string) map[string]string {
	rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(filePath), "./"))
	if rel == "" || !strings.HasSuffix(strings.ToLower(rel), ".gleam") {
		return unsaved
	}
	if strings.HasPrefix(rel, "src/") || strings.HasPrefix(rel, "test/") {
		return unsaved
	}
	if unsaved != nil {
		if _, exists := unsaved[rel]; exists {
			return unsaved
		}
	}
	raw, err := s.ws.ReadFile(rel)
	if err != nil {
		return unsaved
	}
	merged := make(map[string]string, len(unsaved)+1)
	for k, v := range unsaved {
		merged[k] = v
	}
	merged[rel] = raw
	return merged
}

func (s *IDEServer) handleRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target      string            `json:"target"`
		FilePath    string            `json:"filePath"`
		EntryModule string            `json:"entryModule"`
		EntryFn     string            `json:"entryFn"`
		Unsaved     map[string]string `json:"unsaved"`
	}
	_ = decodeJSON(r, &req)

	s.mu.Lock()
	mergedUnsaved := s.ensureExtraGleamFileInMapLocked(req.Unsaved, req.FilePath)
	pa, cfg := s.analyzeLocked(mergedUnsaved, req.Target)
	rootDir := s.ws.RootDir
	s.mu.Unlock()

	res := s.tc.RunFile(rootDir, cfg, pa, pa.Target, req.FilePath, req.EntryModule, req.EntryFn, mergedUnsaved)
	writeJSON(w, http.StatusOK, res)
}

func (s *IDEServer) handleTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target      string            `json:"target"`
		Filter      string            `json:"filter"`
		CompareBoth bool              `json:"compareBoth"`
		Unsaved     map[string]string `json:"unsaved"`
	}
	_ = decodeJSON(r, &req)

	s.mu.Lock()
	rootDir := s.ws.RootDir
	if req.CompareBoth {
		paJS, cfg := s.analyzeLocked(req.Unsaved, string(gleam.TargetJavaScript))
		paBeam, _ := s.analyzeLocked(req.Unsaved, string(gleam.TargetBeam))
		s.mu.Unlock()

		jsRes := s.tc.RunTests(rootDir, cfg, paJS, gleam.TargetJavaScript, req.Filter)
		beamRes := s.tc.RunTests(rootDir, cfg, paBeam, gleam.TargetBeam, req.Filter)
		writeJSON(w, http.StatusOK, map[string]any{
			"compareBoth": true,
			"comparison": toolchain.DualTestComparison{
				JavaScript: jsRes,
				Beam:       beamRes,
			},
		})
		return
	}
	pa, cfg := s.analyzeLocked(req.Unsaved, req.Target)
	s.mu.Unlock()

	suite := s.tc.RunTests(rootDir, cfg, pa, pa.Target, req.Filter)
	writeJSON(w, http.StatusOK, suite)
}

func (s *IDEServer) handleDebugStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target      string            `json:"target"`
		FilePath    string            `json:"filePath"`
		EntryModule string            `json:"entryModule"`
		EntryFn     string            `json:"entryFn"`
		Breakpoints map[string][]int  `json:"breakpoints"`
		StopOnEntry bool              `json:"stopOnEntry"`
		Unsaved     map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.mu.Lock()
	mergedUnsaved := s.ensureExtraGleamFileInMapLocked(req.Unsaved, req.FilePath)
	pa, cfg := s.analyzeLocked(mergedUnsaved, req.Target)
	s.mu.Unlock()

	entryMod := req.EntryModule
	entryFn := req.EntryFn
	if req.FilePath != "" && entryMod == "" && entryFn == "" {
		resMod, resFn, _, _ := toolchain.ResolveFileEntry(pa, cfg, req.FilePath)
		if resMod != "" {
			entryMod = resMod
		}
		if resFn != "" {
			entryFn = resFn
		}
	}
	if entryMod == "" {
		entryMod = cfg.Name
	}
	if entryFn == "" {
		entryFn = "main"
	}

	dc, state := gleam.StartDebugSession(pa, pa.Target, entryMod, entryFn, req.Breakpoints, req.StopOnEntry)
	s.mu.Lock()
	if state.Status == "paused" {
		s.debugSessions[dc.SessionID] = dc
	}
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, state)
}

func (s *IDEServer) handleDebugStep(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID string            `json:"sessionId"`
		Action    gleam.DebugAction `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	dc, ok := s.debugSessions[req.SessionID]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("debug session '%s' is no longer active", req.SessionID))
		return
	}

	state := dc.Step(req.Action)
	if state.Status != "paused" {
		s.mu.Lock()
		delete(s.debugSessions, req.SessionID)
		s.mu.Unlock()
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *IDEServer) handleDebugBreakpoints(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID   string           `json:"sessionId"`
		Breakpoints map[string][]int `json:"breakpoints"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	if dc, ok := s.debugSessions[req.SessionID]; ok {
		dc.UpdateBreakpoints(req.Breakpoints)
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *IDEServer) handleDebugEval(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SessionID  string `json:"sessionId"`
		Expression string `json:"expression"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	dc, ok := s.debugSessions[req.SessionID]
	s.mu.Unlock()
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("no paused debug session"))
		return
	}
	val, typ, err := dc.EvalInPausedFrame(req.Expression)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": val, "type": typ})
}

func (s *IDEServer) handleREPLEval(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Input   string            `json:"input"`
		Target  string            `json:"target"`
		Reset   bool              `json:"reset"`
		Unsaved map[string]string `json:"unsaved"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.Reset {
		s.repl.Reset()
		writeJSON(w, http.StatusOK, gleam.REPLResult{Value: "\"REPL cleared\"", Type: "String"})
		return
	}

	s.mu.Lock()
	cfg := s.loadConfigLocked()
	target := cfg.Target
	if req.Target != "" {
		target = gleam.NormalizeTarget(req.Target)
	}
	gleamFiles, _ := s.ws.LoadGleamSources(req.Unsaved)
	s.mu.Unlock()

	res := s.repl.Eval(req.Input, gleamFiles, target)
	writeJSON(w, http.StatusOK, res)
}

func (s *IDEServer) handleTerminalExec(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cmdLine := strings.TrimSpace(req.Command)
	if cmdLine == "" {
		writeJSON(w, http.StatusOK, map[string]any{"stdout": "", "stderr": "", "exitCode": 0, "cwd": s.termCwd})
		return
	}

	// Built-in `cd` persistence across terminal invocations
	if strings.HasPrefix(cmdLine, "cd ") || cmdLine == "cd" {
		s.mu.Lock()
		targetDir := strings.Trim(strings.TrimSpace(strings.TrimPrefix(cmdLine, "cd")), `"'`)
		if targetDir == "" {
			s.termCwd = s.ws.RootDir
		} else {
			if !filepath.IsAbs(targetDir) {
				targetDir = filepath.Join(s.termCwd, targetDir)
			}
			if info, err := os.Stat(targetDir); err == nil && info.IsDir() {
				s.termCwd = filepath.Clean(targetDir)
			} else {
				cwd := s.termCwd
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, map[string]any{"stdout": "", "stderr": "cd: directory not found: " + targetDir, "exitCode": 1, "cwd": cwd})
				return
			}
		}
		cwd := s.termCwd
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"stdout": "", "stderr": "", "exitCode": 0, "cwd": cwd})
		return
	}

	// Intercept `gleam build`, `gleam run`, `gleam test`, `gleam format` when external `gleam` CLI is not installed!
	if strings.HasPrefix(cmdLine, "gleam ") || cmdLine == "gleam" {
		if _, err := exec.LookPath("gleam"); err != nil {
			out, errOut, code := s.emulateGleamCLICommand(cmdLine)
			writeJSON(w, http.StatusOK, map[string]any{
				"stdout":   out,
				"stderr":   errOut,
				"exitCode": code,
				"cwd":      s.termCwd,
			})
			return
		}
	}

	s.mu.Lock()
	cwd := s.termCwd
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", cmdLine)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", cmdLine)
	}
	procutil.HideWindow(cmd)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			code = 1
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stdout":   stdout.String(),
		"stderr":   stderr.String(),
		"exitCode": code,
		"cwd":      cwd,
	})
}

// emulateGleamCLICommand lets terminal users run `gleam run --target javascript`, `gleam run --target erlang`,
// `gleam build`, `gleam test`, `gleam format`, and `gleam --version` seamlessly even when `gleam` binary isn't on PATH!
func (s *IDEServer) emulateGleamCLICommand(cmdLine string) (string, string, int) {
	fields := strings.Fields(cmdLine)
	if len(fields) <= 1 || fields[1] == "--version" || fields[1] == "-V" {
		return "gleam 1.x (Gleam Studio Native Go Engine — Dual Target JS/BEAM)\n", "", 0
	}
	sub := fields[1]
	targetOverride := ""
	for i := 2; i < len(fields); i++ {
		if (fields[i] == "--target" || fields[i] == "-t") && i+1 < len(fields) {
			targetOverride = fields[i+1]
		} else if strings.HasPrefix(fields[i], "--target=") {
			targetOverride = strings.TrimPrefix(fields[i], "--target=")
		}
	}

	s.mu.Lock()
	pa, cfg := s.analyzeLocked(nil, targetOverride)
	rootDir := s.ws.RootDir
	s.mu.Unlock()

	switch sub {
	case "build", "check":
		b := s.tc.Build(rootDir, cfg, pa, pa.Target)
		if !b.Success {
			return "", b.Logs, 1
		}
		return b.Logs, "", 0
	case "run":
		res := s.tc.Run(rootDir, cfg, pa, pa.Target, "")
		code := res.ExitCode
		return res.Stdout, res.Stderr, code
	case "test":
		suite := s.tc.RunTests(rootDir, cfg, pa, pa.Target, "")
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("Running %d test(s) on target '%s' (%s)...\n", suite.Total, suite.Target, suite.Engine))
		for _, tc := range suite.Tests {
			if tc.Passed {
				sb.WriteString(fmt.Sprintf("  PASS  %s.%s (%.2fms)\n", tc.Module, tc.Name, tc.DurationMs))
			} else {
				sb.WriteString(fmt.Sprintf("  FAIL  %s.%s: %s\n", tc.Module, tc.Name, tc.Error))
			}
		}
		sb.WriteString(fmt.Sprintf("\n%d passed, %d failed (%.2fms)\n", suite.Passed, suite.Failed, suite.DurationMs))
		code := 0
		if suite.Failed > 0 {
			code = 1
		}
		return sb.String(), "", code
	case "deps", "update":
		upgrade := sub == "update" || (len(fields) >= 3 && fields[2] == "update")
		syncRes, err := s.tc.SyncDependencies(context.Background(), rootDir, toolchain.HexSyncOptions{
			UpgradeLatest: upgrade,
		})
		s.mu.Lock()
		s.ws.InvalidatePackageCache()
		s.mu.Unlock()
		if err != nil {
			return "", err.Error() + "\n", 1
		}
		return syncRes.Logs, "", 0
	case "format":
		s.mu.Lock()
		gleamFiles, _ := s.ws.LoadGleamSources(nil)
		count := 0
		for rel, src := range gleamFiles {
			if fmtSrc, err := gleam.FormatSource(src); err == nil && fmtSrc != src {
				_ = s.ws.WriteFile(rel, fmtSrc)
				count++
			}
		}
		s.mu.Unlock()
		return fmt.Sprintf("Formatted Gleam workspace (%d file(s) updated).\n", count), "", 0
	default:
		return fmt.Sprintf("Gleam Studio CLI Emulator: supported subcommands: build, check, run, test, format, --version (accepts --target erlang|javascript)\n"), "", 0
	}
}

func (s *IDEServer) handleSearch(w http.ResponseWriter, r *http.Request) {
	var opts workspace.SearchOptions
	if err := decodeJSON(r, &opts); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	matches, err := s.ws.Search(opts)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches})
}

func (s *IDEServer) handleSearchReplace(w http.ResponseWriter, r *http.Request) {
	var opts workspace.SearchOptions
	if err := decodeJSON(r, &opts); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	filesChanged, replacements, err := s.ws.ReplaceAll(opts)
	pa, _ := s.analyzeLocked(nil, "")
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"filesChanged": filesChanged,
		"replacements": replacements,
		"diagnostics":  pa.AllDiags,
	})
}

func (s *IDEServer) currentWS() (*workspace.Manager, bool) {
	s.mu.Lock()
	ws := s.ws
	incBuild := s.settings.IncludeBuild
	s.mu.Unlock()
	return ws, incBuild
}

func (s *IDEServer) handleGitStatus(w http.ResponseWriter, r *http.Request) {
	ws, _ := s.currentWS()
	st := ws.GetGitStatusContext(r.Context())
	writeJSON(w, http.StatusOK, st)
}

func (s *IDEServer) handleGitInit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DefaultBranch string `json:"defaultBranch"`
	}
	_ = decodeJSON(r, &req)
	ws, incBuild := s.currentWS()
	err := ws.GitInit(req.DefaultBranch)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"git": st, "tree": tree})
}

func (s *IDEServer) handleGitConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserName  string `json:"userName"`
		UserEmail string `json:"userEmail"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ws, _ := s.currentWS()
	err := ws.GitSetUserConfig(req.UserName, req.UserEmail)
	st := ws.GetGitStatusContext(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"git": st})
}

func (s *IDEServer) handleGitClone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		URL     string `json:"url"`
		DestDir string `json:"destDir"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	dest := strings.TrimSpace(req.DestDir)
	if dest == "" {
		s.mu.Lock()
		parent := filepath.Dir(s.ws.RootDir)
		s.mu.Unlock()
		base := strings.TrimSuffix(filepath.Base(strings.TrimRight(req.URL, "/\\")), ".git")
		if base == "" || base == "." {
			base = "cloned_repo"
		}
		dest = filepath.Join(parent, base)
	}
	clonedDir, err := workspace.GitClone(req.URL, dest)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	newWS, err := workspace.NewManager(clonedDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.mu.Lock()
	s.ws = newWS
	s.tc.WorkspaceDir = newWS.RootDir
	s.termCwd = newWS.RootDir
	s.repl.Reset()
	s.mu.Unlock()

	s.handleState(w, r)
}

func (s *IDEServer) handleGitStage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		All  bool   `json:"all"`
	}
	_ = decodeJSON(r, &req)
	ws, incBuild := s.currentWS()
	err := ws.GitStage(req.Path, req.All)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"git": st, "tree": tree})
}

func (s *IDEServer) handleGitUnstage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
		All  bool   `json:"all"`
	}
	_ = decodeJSON(r, &req)
	ws, incBuild := s.currentWS()
	err := ws.GitUnstage(req.Path, req.All)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"git": st, "tree": tree})
}

func (s *IDEServer) handleGitDiscard(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path      string `json:"path"`
		Untracked bool   `json:"untracked"`
	}
	_ = decodeJSON(r, &req)
	ws, incBuild := s.currentWS()
	err := ws.GitDiscard(req.Path, req.Untracked)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"git": st, "tree": tree})
}

func (s *IDEServer) handleGitDiff(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	staged := r.URL.Query().Get("staged") == "true"
	ws, _ := s.currentWS()
	res, err := ws.GitDiffContext(r.Context(), path, staged)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *IDEServer) handleGitCommit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
		Amend   bool   `json:"amend"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ws, incBuild := s.currentWS()
	out, err := ws.GitCommit(req.Message, req.Amend)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitRevert(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hash string `json:"hash"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ws, incBuild := s.currentWS()
	out, err := ws.GitRevertCommit(req.Hash)
	st := ws.GetGitStatusContext(r.Context())
	tree, _ := ws.Tree(incBuild, st.FileStatusMap)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitLog(w http.ResponseWriter, r *http.Request) {
	ref := r.URL.Query().Get("ref")
	search := r.URL.Query().Get("search")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 60
	}
	ws, _ := s.currentWS()
	commits, err := ws.GitLogContext(r.Context(), ref, search, limit)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"commits": commits})
}

func (s *IDEServer) handleGitShow(w http.ResponseWriter, r *http.Request) {
	hash := r.URL.Query().Get("hash")
	summaryOnly := r.URL.Query().Get("summary") == "1" || r.URL.Query().Get("summary") == "true"
	ws, _ := s.currentWS()
	detail, err := ws.GitShowCommitContext(r.Context(), hash, summaryOnly)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *IDEServer) handleGitCommitDiff(w http.ResponseWriter, r *http.Request) {
	hash := r.URL.Query().Get("hash")
	path := r.URL.Query().Get("path")
	ws, _ := s.currentWS()
	res, err := ws.GitCommitFileDiff(r.Context(), hash, path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *IDEServer) handleGitFileAt(w http.ResponseWriter, r *http.Request) {
	hash := r.URL.Query().Get("hash")
	path := r.URL.Query().Get("path")
	ws, _ := s.currentWS()
	content, err := ws.GitFileAtCommitContext(r.Context(), hash, path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hash": hash, "path": path, "content": content})
}

func (s *IDEServer) handleGitCheckout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Branch     string `json:"branch"`
		Create     bool   `json:"create"`
		StartPoint string `json:"startPoint"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	out, err := s.ws.GitCheckout(req.Branch, req.Create, req.StartPoint)
	st := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, st.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitBranchOp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string `json:"action"` // "rename" | "delete" | "merge"
		Branch  string `json:"branch"`
		NewName string `json:"newName"`
		Force   bool   `json:"force"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	var out string
	var err error
	switch req.Action {
	case "rename":
		out, err = s.ws.GitBranchRename(req.Branch, req.NewName)
	case "delete":
		out, err = s.ws.GitBranchDelete(req.Branch, req.Force)
	case "merge":
		out, err = s.ws.GitMerge(req.Branch)
	default:
		err = fmt.Errorf("unknown branch action: %s", req.Action)
	}
	st := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, st.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitRemoteOp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string `json:"action"` // "add" | "set-url" | "rename" | "remove"
		Name    string `json:"name"`
		NewName string `json:"newName"`
		URL     string `json:"url"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	out, err := s.ws.GitRemoteOp(req.Action, req.Name, req.NewName, req.URL)
	st := s.ws.GetGitStatus()
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st})
}

func (s *IDEServer) handleGitFetch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Remote string `json:"remote"`
		Prune  bool   `json:"prune"`
	}
	_ = decodeJSON(r, &req)
	s.mu.Lock()
	ws := s.ws
	s.mu.Unlock()

	out, err := ws.GitFetch(req.Remote, req.Prune)

	s.mu.Lock()
	st := s.ws.GetGitStatus()
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st})
}

func (s *IDEServer) handleGitPull(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Remote string `json:"remote"`
		Branch string `json:"branch"`
		Rebase bool   `json:"rebase"`
	}
	_ = decodeJSON(r, &req)
	s.mu.Lock()
	ws := s.ws
	s.mu.Unlock()

	out, err := ws.GitPull(req.Remote, req.Branch, req.Rebase)

	s.mu.Lock()
	st := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, st.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitPush(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Remote         string `json:"remote"`
		Branch         string `json:"branch"`
		SetUpstream    bool   `json:"setUpstream"`
		PushTags       bool   `json:"pushTags"`
		ForceWithLease bool   `json:"forceWithLease"`
	}
	_ = decodeJSON(r, &req)
	s.mu.Lock()
	ws := s.ws
	s.mu.Unlock()

	out, err := ws.GitPush(req.Remote, req.Branch, req.SetUpstream, req.PushTags, req.ForceWithLease)

	s.mu.Lock()
	st := s.ws.GetGitStatus()
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st})
}

func (s *IDEServer) handleGitStash(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action           string `json:"action"` // "push" | "pop" | "apply" | "drop" | "show"
		Ref              string `json:"ref"`
		Message          string `json:"message"`
		IncludeUntracked bool   `json:"includeUntracked"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	out, err := s.ws.GitStashOp(req.Action, req.Ref, req.Message, req.IncludeUntracked)
	st := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(s.settings.IncludeBuild, st.FileStatusMap)
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st, "tree": tree})
}

func (s *IDEServer) handleGitTag(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action  string `json:"action"` // "create" | "delete"
		Name    string `json:"name"`
		Target  string `json:"target"`
		Message string `json:"message"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	out, err := s.ws.GitTagOp(req.Action, req.Name, req.Target, req.Message)
	st := s.ws.GetGitStatus()
	s.mu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"output": out, "git": st})
}

func (s *IDEServer) handlePackageCatalog(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg := s.loadConfigLocked()
	wsRoot := s.ws.RootDir
	cacheDir := s.tc.HexCacheDir
	s.mu.Unlock()
	if cacheDir == "" {
		cacheDir = toolchain.DefaultHexCacheDir()
	}

	cat := toolchain.BuiltinHexCatalog()
	for i := range cat {
		// Overlay real synced version if available in workspace build/packages or global Hex cache
		wsToml := filepath.Join(wsRoot, "build", "packages", cat[i].Name, "gleam.toml")
		if raw, err := os.ReadFile(wsToml); err == nil {
			if pCfg := toolchain.ParseGleamToml(string(raw)); pCfg.Version != "" {
				cat[i].Version = pCfg.Version
				continue
			}
		}
		if _, cachedVer := toolchain.FindCachedHexPackageDir(cacheDir, cat[i].Name, ""); cachedVer != "" {
			if toolchain.CompareSemVer(cachedVer, cat[i].Version) > 0 {
				cat[i].Version = cachedVer
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"catalog": cat,
		"config":  cfg,
	})
}

func (s *IDEServer) handlePackageSync(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UpgradeLatest bool              `json:"upgradeLatest"`
		Packages      []string          `json:"packages"`
		Unsaved       map[string]string `json:"unsaved"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}

	s.mu.Lock()
	ws := s.ws
	wsRoot := ws.RootDir
	incBuild := s.settings.IncludeBuild
	s.mu.Unlock()

	syncRes, err := s.tc.SyncDependencies(r.Context(), wsRoot, toolchain.HexSyncOptions{
		UpgradeLatest: req.UpgradeLatest,
		OnlyPackages:  req.Packages,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	s.mu.Lock()
	if s.tc.HexCacheDir != "" {
		s.ws.ExternalCacheDir = s.tc.HexCacheDir
	}
	s.ws.InvalidatePackageCache()
	pa, cfg := s.analyzeLocked(req.Unsaved, "")
	gitSt := s.ws.GetGitStatus()
	tree, _ := s.ws.Tree(incBuild, gitSt.FileStatusMap)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              syncRes.Success,
		"sync":            syncRes,
		"config":          cfg,
		"tree":            tree,
		"diagnostics":     pa.AllDiags,
		"targetSummary":   pa.TargetSummary,
		"symbolsByModule": pa.SymbolsByMod,
	})
}

func (s *IDEServer) handlePackageUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		Constraint string `json:"constraint"`
		Dev        bool   `json:"dev"`
		Remove     bool   `json:"remove"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := s.ws.ReadFile("gleam.toml")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	updated := toolchain.UpsertDependency(raw, req.Name, req.Constraint, req.Dev, req.Remove)
	if err := s.ws.WriteFile("gleam.toml", updated); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	cfg := toolchain.ParseGleamToml(updated)
	writeJSON(w, http.StatusOK, map[string]any{
		"config":    cfg,
		"gleamToml": updated,
	})
}

func (s *IDEServer) handleDesktopPickFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		StartDir string `json:"startDir"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}

	s.mu.Lock()
	ideBase := s.IDEBaseDir
	picker := s.Desktop.PickFolder
	s.mu.Unlock()

	if ideBase == "" {
		ideBase = ResolveIDEBaseDir()
	}
	startDir := strings.TrimSpace(req.StartDir)
	if startDir == "" {
		// Always start folder selection from the directory where the IDE itself is stored!
		startDir = ideBase
	}
	if abs, err := filepath.Abs(startDir); err == nil {
		if info, stErr := os.Stat(abs); stErr == nil && info.IsDir() {
			startDir = abs
		} else {
			startDir = ideBase
		}
	}

	if picker == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"supported":  false,
			"ideBaseDir": ideBase,
			"startDir":   startDir,
		})
		return
	}
	chosen, err := picker(startDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if strings.TrimSpace(chosen) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"supported":  true,
			"cancelled":  true,
			"ideBaseDir": ideBase,
			"startDir":   startDir,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"supported":  true,
		"cancelled":  false,
		"path":       chosen,
		"ideBaseDir": ideBase,
		"startDir":   startDir,
	})
}

func (s *IDEServer) handleDesktopReveal(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	_ = decodeJSON(r, &req)

	s.mu.Lock()
	targetAbs, err := s.ws.SafePath(req.Path)
	if err != nil || req.Path == "" {
		targetAbs = s.ws.RootDir
	}
	revealer := s.Desktop.RevealInExplorer
	s.mu.Unlock()

	if revealer != nil {
		if err := revealer(targetAbs); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}

	if runtime.GOOS == "windows" {
		_ = exec.Command("explorer.exe", "/select,"+targetAbs).Start()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *IDEServer) handleDesktopWindow(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Action string `json:"action"` // "title" | "fullscreen" | "quit"
		Title  string `json:"title"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	switch req.Action {
	case "title":
		if s.Desktop.SetWindowTitle != nil && req.Title != "" {
			s.Desktop.SetWindowTitle(req.Title)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "fullscreen":
		fs := false
		if s.Desktop.ToggleFullscreen != nil {
			fs = s.Desktop.ToggleFullscreen()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fullscreen": fs})
	case "quit":
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		if s.Desktop.QuitApp != nil {
			go func() {
				time.Sleep(60 * time.Millisecond)
				s.Desktop.QuitApp()
			}()
		}
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": false})
	}
}

func sanitizePkgName(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var sb strings.Builder
	for _, r := range raw {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			sb.WriteRune(r)
		} else if r == '-' || r == ' ' {
			sb.WriteByte('_')
		}
	}
	res := strings.Trim(sb.String(), "_")
	if len(res) > 0 && res[0] >= '0' && res[0] <= '9' {
		res = "app_" + res
	}
	return res
}
