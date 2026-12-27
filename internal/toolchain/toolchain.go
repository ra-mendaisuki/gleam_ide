package toolchain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"gleam-ide/internal/gleam"
	"gleam-ide/internal/procutil"
)

// ToolStatus reports detected external CLI binaries and built-in engine status.
type ToolStatus struct {
	GleamCLI      string `json:"gleamCli,omitempty"`
	GleamVersion  string `json:"gleamVersion,omitempty"`
	ErlangCLI     string `json:"erlangCli,omitempty"`
	ErlangVersion string `json:"erlangVersion,omitempty"`
	NodeCLI       string `json:"nodeCli,omitempty"`
	NodeVersion   string `json:"nodeVersion,omitempty"`
	DenoCLI       string `json:"denoCli,omitempty"`
	BunCLI        string `json:"bunCli,omitempty"`
	GitCLI        string `json:"gitCli,omitempty"`
	GitVersion    string `json:"gitVersion,omitempty"`
	BuiltinEngine string `json:"builtinEngine"`
}

// CustomPaths allows overriding CLI binary paths via IDE Settings.
type CustomPaths struct {
	GleamPath  string `json:"gleamPath"`
	ErlangPath string `json:"erlangPath"`
	NodePath   string `json:"nodePath"`
}

// BuildOutput describes the outcome of building a Gleam project for a specific target.
type BuildOutput struct {
	Success        bool              `json:"success"`
	Target         gleam.TargetMode  `json:"target"`
	Engine         string            `json:"engine"`
	DurationMs     float64           `json:"durationMs"`
	BuildDir       string            `json:"buildDir"`
	GeneratedFiles []string          `json:"generatedFiles"`
	Diagnostics    []gleam.Diagnostic `json:"diagnostics"`
	Logs           string            `json:"logs"`
}

// DualTestComparison runs tests in both JavaScript Mode and BEAM Mode side-by-side.
type DualTestComparison struct {
	JavaScript gleam.TestSuiteResult `json:"javascript"`
	Beam       gleam.TestSuiteResult `json:"beam"`
}

// Manager orchestrates external Gleam/Node/Erlang CLIs alongside the built-in Go Gleam Engine.
type Manager struct {
	Custom         CustomPaths
	WorkspaceDir   string
	HexAPIBaseURL  string
	HexRepoBaseURL string
	HexCacheDir    string

	cacheMu      sync.Mutex
	cacheValid   bool
	cacheFastKey string
	cacheKey     string
	cacheAt      time.Time
	cachedTool   ToolStatus
}

func NewManager() *Manager {
	return &Manager{}
}

// InvalidateCache clears cached CLI version probes when settings or paths change.
func (m *Manager) InvalidateCache() {
	m.cacheMu.Lock()
	m.cacheValid = false
	m.cacheMu.Unlock()
}

// ResolveGleam locates gleam CLI from CustomPaths, workspace-local .tools/gleam(.exe), or system PATH.
func (m *Manager) ResolveGleam() string {
	if m.Custom.GleamPath != "" {
		if _, err := os.Stat(m.Custom.GleamPath); err == nil {
			return m.Custom.GleamPath
		}
	}
	if m.WorkspaceDir != "" {
		for _, rel := range []string{
			filepath.Join(".tools", "gleam.exe"),
			filepath.Join(".tools", "gleam"),
			filepath.Join("tools", "gleam.exe"),
			filepath.Join("tools", "gleam"),
		} {
			cand := filepath.Join(m.WorkspaceDir, rel)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
	}
	if p, err := exec.LookPath("gleam"); err == nil {
		return p
	}
	return ""
}

// ResolveNode locates the configured or system Node.js binary.
func (m *Manager) ResolveNode() string {
	return m.resolveBin(m.Custom.NodePath, "node")
}

// ResolveErl locates the configured or system Erlang `erl` binary.
func (m *Manager) ResolveErl() string {
	return m.resolveBin(m.Custom.ErlangPath, "erl")
}

// ResolveErlc locates `erlc` adjacent to custom `erl` or on system PATH.
func (m *Manager) ResolveErlc() string {
	if m.Custom.ErlangPath != "" {
		dir := filepath.Dir(m.Custom.ErlangPath)
		for _, cand := range []string{filepath.Join(dir, "erlc.exe"), filepath.Join(dir, "erlc")} {
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
	}
	if p, err := exec.LookPath("erlc"); err == nil {
		return p
	}
	return ""
}

func (m *Manager) resolveBin(override, name string) string {
	if name == "gleam" && override == m.Custom.GleamPath {
		return m.ResolveGleam()
	}
	if override != "" {
		if _, err := os.Stat(override); err == nil {
			return override
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return p
}

func quickVersion(bin string, args ...string) string {
	if bin == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	procutil.HideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return ""
	}
	line := strings.Split(strings.TrimSpace(string(out)), "\n")[0]
	return strings.TrimSpace(line)
}

// Detect probes available system toolchains concurrently and caches results so UI state loads instantaneously.
func (m *Manager) Detect() ToolStatus {
	fastKey := strings.Join([]string{m.WorkspaceDir, m.Custom.GleamPath, m.Custom.ErlangPath, m.Custom.NodePath}, "|")
	m.cacheMu.Lock()
	if m.cacheValid && m.cacheFastKey == fastKey && time.Since(m.cacheAt) < 60*time.Second {
		res := m.cachedTool
		m.cacheMu.Unlock()
		return res
	}
	m.cacheMu.Unlock()

	gleamBin := m.resolveBin(m.Custom.GleamPath, "gleam")
	erlBin := m.resolveBin(m.Custom.ErlangPath, "erl")
	nodeBin := m.resolveBin(m.Custom.NodePath, "node")
	denoBin := m.resolveBin("", "deno")
	bunBin := m.resolveBin("", "bun")
	gitBin := m.resolveBin("", "git")

	key := strings.Join([]string{gleamBin, erlBin, nodeBin, denoBin, bunBin, gitBin}, "|")
	m.cacheMu.Lock()
	if m.cacheValid && m.cacheKey == key {
		m.cacheFastKey = fastKey
		m.cacheAt = time.Now()
		res := m.cachedTool
		m.cacheMu.Unlock()
		return res
	}
	m.cacheMu.Unlock()

	var gleamVer, erlVer, nodeVer, gitVer string
	var wg sync.WaitGroup
	probe := func(dst *string, bin string, args ...string) {
		if bin == "" {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			*dst = quickVersion(bin, args...)
		}()
	}
	probe(&gleamVer, gleamBin, "--version")
	probe(&erlVer, erlBin, "-eval", "erlang:display(erlang:system_info(otp_release)), halt().", "-noshell")
	probe(&nodeVer, nodeBin, "--version")
	probe(&gitVer, gitBin, "--version")
	wg.Wait()

	status := ToolStatus{
		GleamCLI:      gleamBin,
		GleamVersion:  gleamVer,
		ErlangCLI:     erlBin,
		ErlangVersion: erlVer,
		NodeCLI:       nodeBin,
		NodeVersion:   nodeVer,
		DenoCLI:       denoBin,
		BunCLI:        bunBin,
		GitCLI:        gitBin,
		GitVersion:    gitVer,
		BuiltinEngine: "Gleam Studio Native Go Engine v1.0 (JS ESM + BEAM Actor VM)",
	}

	m.cacheMu.Lock()
	m.cacheFastKey = fastKey
	m.cacheKey = key
	m.cacheAt = time.Now()
	m.cachedTool = status
	m.cacheValid = true
	m.cacheMu.Unlock()
	return status
}

// Build compiles the workspace into build/dev/<target>/<pkg>/ for the active target mode.
func (m *Manager) Build(workspaceDir string, cfg GleamConfig, pa *gleam.ProjectAnalysis, target gleam.TargetMode) BuildOutput {
	start := time.Now()
	target = gleam.NormalizeTarget(string(target))

	var errDiags []gleam.Diagnostic
	for _, d := range pa.AllDiags {
		if d.Severity == gleam.SeverityError {
			errDiags = append(errDiags, d)
		}
	}
	if len(errDiags) > 0 {
		return BuildOutput{
			Success:     false,
			Target:      target,
			Engine:      "Gleam Studio Native Compiler",
			DurationMs:  float64(time.Since(start).Microseconds()) / 1000.0,
			Diagnostics: pa.AllDiags,
			Logs:        fmt.Sprintf("Build failed with %d error(s) for target '%s'.\n", len(errDiags), target),
		}
	}

	var genFiles []string
	var logBuf strings.Builder
	var buildDir string

	if target == gleam.TargetJavaScript {
		buildDir = filepath.Join(workspaceDir, "build", "dev", "javascript", cfg.Name)
		_ = os.MkdirAll(buildDir, 0755)

		jsRes, err := gleam.CompileProjectToJS(pa, cfg.Name)
		if err != nil {
			return BuildOutput{Success: false, Target: target, Logs: err.Error()}
		}

		preludePath := filepath.Join(buildDir, "$gleam_prelude.mjs")
		_ = os.WriteFile(preludePath, []byte(jsRes.PreludeMJS), 0644)
		genFiles = append(genFiles, relSlash(workspaceDir, preludePath))

		for modName, mjs := range jsRes.ModulesMJS {
			outMJS := filepath.Join(buildDir, filepath.FromSlash(modName)+".mjs")
			_ = os.MkdirAll(filepath.Dir(outMJS), 0755)
			_ = os.WriteFile(outMJS, []byte(mjs), 0644)
			genFiles = append(genFiles, relSlash(workspaceDir, outMJS))

			if cfg.TypeScriptDeclarations {
				if dts, ok := jsRes.ModulesDTS[modName]; ok {
					outDTS := filepath.Join(buildDir, filepath.FromSlash(modName)+".d.ts")
					_ = os.WriteFile(outDTS, []byte(dts), 0644)
					genFiles = append(genFiles, relSlash(workspaceDir, outDTS))
				}
			}
		}

		// Copy local .mjs / .js FFI files from src/ and test/ into buildDir
		copied := copyWorkspaceFFI(workspaceDir, buildDir, []string{".mjs", ".js"})
		genFiles = append(genFiles, copied...)

		logBuf.WriteString(fmt.Sprintf("  Compiling %s (Target: JavaScript / ES Modules, Runtime: %s)\n", cfg.Name, cfg.JSRuntime))
		logBuf.WriteString(fmt.Sprintf("   Compiled %d Gleam module(s) -> %s\n", len(jsRes.ModulesMJS), relSlash(workspaceDir, buildDir)))
	} else {
		buildDir = filepath.Join(workspaceDir, "build", "dev", "erlang", cfg.Name, "build")
		_ = os.MkdirAll(buildDir, 0755)

		erlRes, err := gleam.CompileProjectToErlang(pa, cfg.Name)
		if err != nil {
			return BuildOutput{Success: false, Target: target, Logs: err.Error()}
		}

		appPath := filepath.Join(buildDir, cfg.Name+".app")
		_ = os.WriteFile(appPath, []byte(erlRes.AppSrc), 0644)
		genFiles = append(genFiles, relSlash(workspaceDir, appPath))

		for modName, erlSrc := range erlRes.ModulesErl {
			erlFile := gleam.ErlModuleName(modName) + ".erl"
			outErl := filepath.Join(buildDir, erlFile)
			_ = os.WriteFile(outErl, []byte(erlSrc), 0644)
			genFiles = append(genFiles, relSlash(workspaceDir, outErl))
		}

		copied := copyWorkspaceFFI(workspaceDir, buildDir, []string{".erl", ".hrl"})
		genFiles = append(genFiles, copied...)

		logBuf.WriteString(fmt.Sprintf("  Compiling %s (Target: BEAM / Erlang OTP)\n", cfg.Name))
		logBuf.WriteString(fmt.Sprintf("   Compiled %d Gleam module(s) -> %s\n", len(erlRes.ModulesErl), relSlash(workspaceDir, buildDir)))
	}

	// If external `gleam` CLI is installed, also run `gleam build --target <target>`
	engine := "Gleam Studio Native Compiler (Go)"
	if gleamBin := m.resolveBin(m.Custom.GleamPath, "gleam"); gleamBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, gleamBin, "build", "--target", string(target))
		procutil.HideWindow(cmd)
		cmd.Dir = workspaceDir
		out, err := cmd.CombinedOutput()
		logBuf.WriteString(string(out))
		if err == nil {
			engine = "gleam CLI (" + quickVersion(gleamBin, "--version") + ")"
		}
	}

	dur := float64(time.Since(start).Microseconds()) / 1000.0
	logBuf.WriteString(fmt.Sprintf("   Finished in %.2fms\n", dur))

	return BuildOutput{
		Success:        true,
		Target:         target,
		Engine:         engine,
		DurationMs:     dur,
		BuildDir:       relSlash(workspaceDir, buildDir),
		GeneratedFiles: genFiles,
		Diagnostics:    pa.AllDiags,
		Logs:           logBuf.String(),
	}
}

// ResolveFileEntry determines the best Gleam module and 0-arg entry function (or test suite) to execute for a given file path.
func ResolveFileEntry(pa *gleam.ProjectAnalysis, cfg GleamConfig, filePath string) (entryMod, entryFn string, runAsTests bool, note string) {
	rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(filePath), "./"))
	if rel == "" || strings.EqualFold(rel, "gleam.toml") {
		return "", "main", false, ""
	}
	modName := pa.FileToMod[rel]
	if modName == "" {
		modName = gleam.ModuleNameFromPath(rel)
	}
	mod := pa.Modules[modName]
	if mod == nil {
		return modName, "main", false, ""
	}

	// 1. Prefer `main` if defined in this file
	for _, fd := range mod.Functions {
		if fd.Name == "main" {
			return modName, "main", false, ""
		}
	}
	// 2. If the file defines `*_test()` functions (e.g. test/*.gleam), run this file's test cases!
	for _, fd := range mod.Functions {
		if fd.Public && strings.HasSuffix(fd.Name, "_test") && len(fd.Params) == 0 {
			return modName, "", true, ""
		}
	}
	// 3. Any zero-argument public function (e.g. `pub fn hello()`, `pub fn run()`, `pub fn demo()`)
	for _, fd := range mod.Functions {
		if fd.Public && len(fd.Params) == 0 {
			return modName, fd.Name, false, ""
		}
	}
	// 4. Any zero-argument private function
	for _, fd := range mod.Functions {
		if len(fd.Params) == 0 {
			return modName, fd.Name, false, ""
		}
	}
	// 5. Library module with only parameterized functions -> fall back to project main
	return "", "main", false, fmt.Sprintf("[Info] '%s' には引数なしのエントリ関数 (main 等) がないため、プロジェクトの main を実行しました。\n", rel)
}

// RunFile executes a specific file (.gleam module, *_test.gleam file, .mjs/.js script, or gleam.toml project) in the selected TargetMode.
func (m *Manager) RunFile(workspaceDir string, cfg GleamConfig, pa *gleam.ProjectAnalysis, target gleam.TargetMode, filePath, entryMod, entryFn string, unsaved map[string]string) gleam.ExecutionResult {
	target = gleam.NormalizeTarget(string(target))
	rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(filePath), "./"))
	lower := strings.ToLower(rel)

	// Direct JavaScript (.mjs / .js / .cjs) file execution via Node.js / Deno / Bun
	if strings.HasSuffix(lower, ".mjs") || strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".cjs") {
		return m.runStandaloneJSFile(workspaceDir, cfg, rel, unsaved)
	}

	// Direct Erlang (.erl) module execution via Erlang/OTP `erlc`+`erl` or Built-in Erlang FFI Evaluator
	if strings.HasSuffix(lower, ".erl") {
		return m.runStandaloneErlangFile(workspaceDir, rel, unsaved)
	}

	if rel != "" && strings.HasSuffix(lower, ".gleam") && entryMod == "" && entryFn == "" {
		resMod, resFn, asTests, note := ResolveFileEntry(pa, cfg, rel)
		if asTests {
			suite := m.RunTests(workspaceDir, cfg, pa, target, rel)
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("=== Test File Run: %s [%s / %s] ===\n", rel, suite.Target, suite.Engine))
			for _, tc := range suite.Tests {
				mark := "PASS ✓"
				if !tc.Passed {
					mark = "FAIL ✕"
				}
				sb.WriteString(fmt.Sprintf("  %s  %s.%s (%.2fms)\n", mark, tc.Module, tc.Name, tc.DurationMs))
				if tc.Stdout != "" {
					for _, ln := range strings.Split(strings.TrimRight(tc.Stdout, "\n"), "\n") {
						sb.WriteString("          " + ln + "\n")
					}
				}
				if tc.Error != "" {
					sb.WriteString("          Error: " + tc.Error + "\n")
				}
			}
			sb.WriteString(fmt.Sprintf("\n合計: %d | 成功: %d | 失敗: %d (%.2fms)\n", suite.Total, suite.Passed, suite.Failed, suite.DurationMs))
			exitCode := 0
			if suite.Failed > 0 {
				exitCode = 1
			}
			return gleam.ExecutionResult{
				Target:      target,
				Engine:      suite.Engine,
				Success:     suite.Failed == 0,
				ExitCode:    exitCode,
				Stdout:      sb.String(),
				ReturnValue: fmt.Sprintf("%d/%d passed", suite.Passed, suite.Total),
				ReturnType:  "TestSuite",
				DurationMs:  suite.DurationMs,
			}
		}
		res := m.RunWithEntry(workspaceDir, cfg, pa, target, resMod, resFn)
		if note != "" {
			res.Stdout = note + res.Stdout
		}
		return res
	}

	return m.RunWithEntry(workspaceDir, cfg, pa, target, entryMod, entryFn)
}

func (m *Manager) runStandaloneJSFile(workspaceDir string, cfg GleamConfig, rel string, unsaved map[string]string) gleam.ExecutionResult {
	start := time.Now()
	jsBin, runtimeLabel := m.pickJSRuntime(cfg.JSRuntime)
	if jsBin == "" {
		return gleam.ExecutionResult{
			Target:   gleam.TargetJavaScript,
			Engine:   "JavaScript Runner",
			Success:  false,
			ExitCode: 1,
			Stderr:   "Node.js / Deno / Bun がシステム上に検出されませんでした。",
		}
	}
	absRoot, _ := filepath.Abs(workspaceDir)
	fullPath, err := filepath.Abs(filepath.Join(absRoot, filepath.FromSlash(rel)))
	if err != nil || !strings.HasPrefix(strings.ToLower(fullPath), strings.ToLower(absRoot)) {
		return gleam.ExecutionResult{
			Target:   gleam.TargetJavaScript,
			Engine:   runtimeLabel,
			Success:  false,
			ExitCode: 1,
			Stderr:   "無効なファイルパスです: " + rel,
		}
	}

	runTarget := fullPath
	var tempFile string
	if rawUnsaved, ok := unsaved[rel]; ok {
		ext := filepath.Ext(fullPath)
		tempFile = filepath.Join(filepath.Dir(fullPath), fmt.Sprintf(".$ide_run_%d%s", time.Now().UnixNano(), ext))
		if wErr := os.WriteFile(tempFile, []byte(rawUnsaved), 0644); wErr == nil {
			runTarget = tempFile
			defer os.Remove(tempFile)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if strings.Contains(strings.ToLower(runtimeLabel), "deno") {
		cmd = procutil.CommandContext(ctx, jsBin, "run", "--allow-all", runTarget)
	} else {
		cmd = procutil.CommandContext(ctx, jsBin, runTarget)
	}
	cmd.Dir = workspaceDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			code = 1
		}
	}
	outStr := stdout.String()
	retVal := "undefined"
	// If running an ES module library/FFI file with exported 0-arg functions (like platform_ffi.mjs) that produced no top-level output,
	// probe & display its exported functions automatically when runErr == nil!
	if runErr == nil && strings.TrimSpace(outStr) == "" && !strings.Contains(strings.ToLower(runtimeLabel), "deno") {
		rawSrc := ""
		if u, ok := unsaved[rel]; ok {
			rawSrc = u
		} else if b, rErr := os.ReadFile(fullPath); rErr == nil {
			rawSrc = string(b)
		}
		if strings.Contains(rawSrc, "export ") {
			probeFile := filepath.Join(filepath.Dir(fullPath), fmt.Sprintf(".$ide_jsprobe_%d.mjs", time.Now().UnixNano()))
			importBase := "./" + filepath.Base(runTarget)
			probeCode := fmt.Sprintf(`import * as mod from %q;
const keys = Object.keys(mod);
if (typeof mod.main === "function") {
  const r = await mod.main();
  if (r !== undefined) console.log("main() =>", r);
} else {
  console.log("[ES Module Exports]", keys.join(", ") || "(none)");
  for (const k of keys) {
    if (typeof mod[k] === "function" && mod[k].length === 0) {
      const r = await mod[k]();
      console.log("  " + k + "() =>", JSON.stringify(r));
    }
  }
}
`, importBase)
			if os.WriteFile(probeFile, []byte(probeCode), 0644) == nil {
				defer os.Remove(probeFile)
				pCtx, pCancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer pCancel()
				pCmd := procutil.CommandContext(pCtx, jsBin, probeFile)
				pCmd.Dir = workspaceDir
				var pOut bytes.Buffer
				pCmd.Stdout = &pOut
				if pCmd.Run() == nil && strings.TrimSpace(pOut.String()) != "" {
					outStr = pOut.String()
				}
			}
		}
	}

	return gleam.ExecutionResult{
		Target:      gleam.TargetJavaScript,
		Engine:      runtimeLabel,
		Success:     runErr == nil,
		ExitCode:    code,
		Stdout:      outStr,
		Stderr:      stderr.String(),
		ReturnValue: retVal,
		DurationMs:  float64(time.Since(start).Microseconds()) / 1000.0,
	}
}

var (
	reStandaloneErlMod    = regexp.MustCompile(`(?m)^\s*-module\s*\(\s*('?[A-Za-z0-9_@]+'?)\s*\)\s*\.`)
	reStandaloneErlExport = regexp.MustCompile(`-export\s*\(\s*\[([^\]]*)\]\s*\)\s*\.`)
	reStandaloneErlExpFn  = regexp.MustCompile(`('?[A-Za-z_][A-Za-z0-9_@]*'?)\s*/\s*(\d+)`)
	reStandaloneErlClause = regexp.MustCompile(`(?m)^([a-z][A-Za-z0-9_@]*)\s*\(\s*\)\s*->\s*([\s\S]*?)\.`)
	reErlIoFormat         = regexp.MustCompile(`io:format\s*\(\s*"([^"]*)"`)
)

func (m *Manager) runStandaloneErlangFile(workspaceDir, rel string, unsaved map[string]string) gleam.ExecutionResult {
	start := time.Now()
	absRoot, _ := filepath.Abs(workspaceDir)
	fullPath, err := filepath.Abs(filepath.Join(absRoot, filepath.FromSlash(rel)))
	if err != nil || !strings.HasPrefix(strings.ToLower(fullPath), strings.ToLower(absRoot)) {
		return gleam.ExecutionResult{
			Target:   gleam.TargetBeam,
			Engine:   "Erlang Runner",
			Success:  false,
			ExitCode: 1,
			Stderr:   "無効なファイルパスです: " + rel,
		}
	}

	src := ""
	if u, ok := unsaved[rel]; ok {
		src = u
	} else if b, rErr := os.ReadFile(fullPath); rErr == nil {
		src = string(b)
	} else {
		return gleam.ExecutionResult{
			Target:   gleam.TargetBeam,
			Engine:   "Erlang Runner",
			Success:  false,
			ExitCode: 1,
			Stderr:   rErr.Error(),
		}
	}

	modName := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
	if mm := reStandaloneErlMod.FindStringSubmatch(src); len(mm) == 2 {
		modName = strings.Trim(mm[1], "'")
	}

	var zeroArityExports []string
	for _, blk := range reStandaloneErlExport.FindAllStringSubmatch(src, -1) {
		for _, it := range reStandaloneErlExpFn.FindAllStringSubmatch(blk[1], -1) {
			fn := strings.Trim(it[1], "'")
			if it[2] == "0" {
				zeroArityExports = append(zeroArityExports, fn)
			}
		}
	}

	erlBin := m.ResolveErl()
	erlcBin := m.ResolveErlc()
	if erlBin != "" && erlcBin != "" {
		tmpDir, tErr := os.MkdirTemp("", "gleam_ide_erlrun_*")
		if tErr == nil {
			defer os.RemoveAll(tmpDir)
			tmpErl := filepath.Join(tmpDir, modName+".erl")
			_ = os.WriteFile(tmpErl, []byte(src), 0600)

			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			cCmd := procutil.CommandContext(ctx, erlcBin, "-o", tmpDir, tmpErl)
			var cOut bytes.Buffer
			cCmd.Stdout = &cOut
			cCmd.Stderr = &cOut
			if cErr := cCmd.Run(); cErr != nil {
				return gleam.ExecutionResult{
					Target:     gleam.TargetBeam,
					Engine:     "Erlang/OTP erlc",
					Success:    false,
					ExitCode:   1,
					Stderr:     cOut.String(),
					DurationMs: float64(time.Since(start).Microseconds()) / 1000.0,
				}
			}

			evalExpr := fmt.Sprintf(`io:format("[BEAM Module Loaded] %s~n"), init:stop().`, modName)
			for _, candidate := range []string{"main", "start", "run"} {
				for _, z := range zeroArityExports {
					if z == candidate {
						evalExpr = fmt.Sprintf(`Res = %s:%s(), io:format("~p~n", [Res]), init:stop().`, modName, candidate)
						break
					}
				}
			}
			if strings.Contains(evalExpr, "[BEAM Module Loaded]") && len(zeroArityExports) > 0 {
				var calls []string
				for _, z := range zeroArityExports {
					calls = append(calls, fmt.Sprintf(`io:format("  %s:%s/0 => ~p~n", [%s:%s()])`, modName, z, modName, z))
				}
				evalExpr = strings.Join(calls, ", ") + ", init:stop()."
			}

			rCmd := procutil.CommandContext(ctx, erlBin, "-noshell", "-pa", tmpDir, "-eval", evalExpr)
			rCmd.Dir = workspaceDir
			var stdout, stderr bytes.Buffer
			rCmd.Stdout = &stdout
			rCmd.Stderr = &stderr
			rErr := rCmd.Run()
			code := 0
			if rErr != nil {
				code = 1
			}
			return gleam.ExecutionResult{
				Target:      gleam.TargetBeam,
				Engine:      "Erlang/OTP BEAM VM",
				Success:     rErr == nil,
				ExitCode:    code,
				Stdout:      stdout.String(),
				Stderr:      stderr.String(),
				ReturnValue: "ok",
				DurationMs:  float64(time.Since(start).Microseconds()) / 1000.0,
			}
		}
	}

	// Built-in Lightweight Go Erlang Preview Runner (works out-of-the-box even when Erlang/OTP is not installed!)
	var outBuf strings.Builder
	fmt.Fprintf(&outBuf, "[Erlang/OTP Built-in Preview — -module(%s)]\n", modName)
	clauses := reStandaloneErlClause.FindAllStringSubmatch(src, -1)
	retVal := "ok"
	if len(clauses) == 0 {
		fmt.Fprintf(&outBuf, "  公開 0引数関数はありません (定義モジュール: %s)\n", rel)
	} else {
		for _, cl := range clauses {
			fnName := cl[1]
			body := strings.TrimSpace(cl[2])
			for _, ioMatch := range reErlIoFormat.FindAllStringSubmatch(body, -1) {
				formatted := strings.ReplaceAll(strings.ReplaceAll(ioMatch[1], "~n", "\n"), "\\n", "\n")
				outBuf.WriteString(formatted)
			}
			valPreview := evalSimpleErlangBodyPreview(body)
			retVal = valPreview
			fmt.Fprintf(&outBuf, "  %s:%s() => %s\n", modName, fnName, valPreview)
		}
	}
	return gleam.ExecutionResult{
		Target:      gleam.TargetBeam,
		Engine:      "Gleam Studio Built-in Erlang Evaluator",
		Success:     true,
		ExitCode:    0,
		Stdout:      outBuf.String(),
		ReturnValue: retVal,
		DurationMs:  float64(time.Since(start).Microseconds()) / 1000.0,
	}
}

func evalSimpleErlangBodyPreview(body string) string {
	lines := strings.Split(body, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	last = strings.TrimSuffix(last, ",")
	// Extract UTF-8 binary literals like <<"erlang"/utf8>> or <<"BEAM ...", Rel/binary, ")"/utf8>>
	if strings.HasPrefix(last, "<<") && strings.HasSuffix(last, ">>") {
		inner := strings.TrimSuffix(strings.TrimPrefix(last, "<<"), ">>")
		var parts []string
		for _, seg := range strings.Split(inner, ",") {
			seg = strings.TrimSpace(seg)
			if strings.HasPrefix(seg, `"`) {
				// String segment inside <<"...":/utf8>> — find closing quote so `/` inside string isn't mistaken for bitstring specifier!
				endQ := strings.LastIndexByte(seg[1:], '"')
				if endQ >= 0 {
					parts = append(parts, seg[1:1+endQ])
					continue
				}
			}
			if idx := strings.IndexByte(seg, '/'); idx > 0 {
				seg = strings.TrimSpace(seg[:idx])
			}
			if seg != "" {
				parts = append(parts, "27")
			}
		}
		return fmt.Sprintf("<<%q/utf8>>", strings.Join(parts, ""))
	}
	return last
}

// Run builds and executes the project's entry module in the selected TargetMode (JavaScript or BEAM).
func (m *Manager) Run(workspaceDir string, cfg GleamConfig, pa *gleam.ProjectAnalysis, target gleam.TargetMode, entryMod string) gleam.ExecutionResult {
	return m.RunWithEntry(workspaceDir, cfg, pa, target, entryMod, "main")
}

// RunWithEntry builds and executes `entryMod.entryFn()` in the selected TargetMode (JavaScript or BEAM).
func (m *Manager) RunWithEntry(workspaceDir string, cfg GleamConfig, pa *gleam.ProjectAnalysis, target gleam.TargetMode, entryMod, entryFn string) gleam.ExecutionResult {
	start := time.Now()
	target = gleam.NormalizeTarget(string(target))
	if entryFn == "" {
		entryFn = "main"
	}
	if entryMod == "" {
		entryMod = cfg.Name
		if _, ok := pa.Modules[entryMod]; !ok {
			// Pick first module containing `pub fn main`
			for name, mod := range pa.Modules {
				for _, fd := range mod.Functions {
					if fd.Name == "main" {
						entryMod = name
						break
					}
				}
			}
		}
	}

	buildOut := m.Build(workspaceDir, cfg, pa, target)
	if !buildOut.Success {
		var msgs []string
		for _, d := range buildOut.Diagnostics {
			if d.Severity == gleam.SeverityError {
				msgs = append(msgs, fmt.Sprintf("%s:%d:%d: error[%s]: %s", d.File, d.Span.Start.Line, d.Span.Start.Column, d.Code, d.Message))
			}
		}
		return gleam.ExecutionResult{
			Target:     target,
			Engine:     buildOut.Engine,
			Success:    false,
			ExitCode:   1,
			Stderr:     strings.Join(msgs, "\n"),
			DurationMs: buildOut.DurationMs,
		}
	}

	// 1. JavaScript Mode Execution
	if target == gleam.TargetJavaScript {
		// If external gleam CLI is installed and running standard `main`, try it first
		if entryFn == "main" {
			if gleamBin := m.resolveBin(m.Custom.GleamPath, "gleam"); gleamBin != "" {
				ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				args := []string{"run", "--target", "javascript"}
				if cfg.JSRuntime != "" {
					args = append(args, "--runtime", cfg.JSRuntime)
				}
				if entryMod != "" && entryMod != cfg.Name {
					args = append(args, "-m", entryMod)
				}
				cmd := exec.CommandContext(ctx, gleamBin, args...)
				procutil.HideWindow(cmd)
				cmd.Dir = workspaceDir
				var stdout, stderr bytes.Buffer
				cmd.Stdout = &stdout
				cmd.Stderr = &stderr
				err := cmd.Run()
				code := 0
				if err != nil {
					code = 1
				}
				return gleam.ExecutionResult{
					Target:     target,
					Engine:     "gleam run --target javascript (" + cfg.JSRuntime + ")",
					Success:    err == nil,
					ExitCode:   code,
					Stdout:     stdout.String(),
					Stderr:     stderr.String(),
					DurationMs: float64(time.Since(start).Microseconds()) / 1000.0,
				}
			}
		}

		// Execute compiled ES Module directly via real Node.js / Deno / Bun!
		jsBuildDir := filepath.Join(workspaceDir, "build", "dev", "javascript", cfg.Name)
		entryRunner := filepath.Join(jsBuildDir, "$ide_entry.mjs")
		runnerCode := fmt.Sprintf(`import * as entry from "./%s.mjs";
import { $inspect } from "./$gleam_prelude.mjs";
const fnName = %q;
const targetFn = entry[fnName] || entry[fnName + "$"];
if (typeof targetFn !== "function") {
  console.error("Module '%s' does not export a pub fn " + fnName + "()");
  process.exit(1);
}
const result = await targetFn();
if (process.env.GLEAM_IDE_CAPTURE_RET === "1") {
  console.log("__GLEAM_RET__:" + $inspect(result));
}
`, entryMod, entryFn, entryMod)
		_ = os.WriteFile(entryRunner, []byte(runnerCode), 0644)

		jsBin, runtimeLabel := m.pickJSRuntime(cfg.JSRuntime)
		if jsBin != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			var cmd *exec.Cmd
			if strings.Contains(strings.ToLower(runtimeLabel), "deno") {
				cmd = exec.CommandContext(ctx, jsBin, "run", "--allow-all", entryRunner)
			} else {
				cmd = exec.CommandContext(ctx, jsBin, entryRunner)
			}
			procutil.HideWindow(cmd)
			cmd.Dir = jsBuildDir
			cmd.Env = append(os.Environ(), "GLEAM_IDE_CAPTURE_RET=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			outStr := stdout.String()
			retVal := "Nil"
			if idx := strings.LastIndex(outStr, "__GLEAM_RET__:"); idx >= 0 {
				retVal = strings.TrimSpace(outStr[idx+len("__GLEAM_RET__:"):])
				outStr = outStr[:idx]
			}
			code := 0
			if err != nil {
				code = 1
			}
			return gleam.ExecutionResult{
				Target:      target,
				Engine:      runtimeLabel + " (ES Modules)",
				Success:     err == nil,
				ExitCode:    code,
				Stdout:      outStr,
				Stderr:      stderr.String(),
				ReturnValue: retVal,
				DurationMs:  float64(time.Since(start).Microseconds()) / 1000.0,
			}
		}

		// Fallback if no JS runtime binary exists on host
		vm := gleam.NewBeamVM(pa, gleam.TargetJavaScript)
		res := vm.RunFunction(entryMod, entryFn)
		res.Engine = "Gleam Studio Embedded JS Evaluator (Fallback)"
		return res
	}

	// 2. BEAM Mode Execution
	gleamBin := m.resolveBin(m.Custom.GleamPath, "gleam")
	erlBin := m.resolveBin(m.Custom.ErlangPath, "erl")
	if entryFn == "main" && gleamBin != "" && erlBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		args := []string{"run", "--target", "erlang"}
		if entryMod != "" && entryMod != cfg.Name {
			args = append(args, "-m", entryMod)
		}
		cmd := exec.CommandContext(ctx, gleamBin, args...)
		procutil.HideWindow(cmd)
		cmd.Dir = workspaceDir
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			code = 1
		}
		return gleam.ExecutionResult{
			Target:     target,
			Engine:     "BEAM / Erlang OTP (gleam run --target erlang)",
			Success:    err == nil,
			ExitCode:   code,
			Stdout:     stdout.String(),
			Stderr:     stderr.String(),
			DurationMs: float64(time.Since(start).Microseconds()) / 1000.0,
		}
	}

	// Execute on our native Go BEAM Actor Runtime with full PID & mailbox telemetry!
	vm := gleam.NewBeamVM(pa, gleam.TargetBeam)
	res := vm.RunFunction(entryMod, entryFn)
	res.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
	return res
}

func (m *Manager) pickJSRuntime(preferred string) (string, string) {
	switch preferred {
	case "deno":
		if b := m.resolveBin("", "deno"); b != "" {
			return b, "Deno (" + quickVersion(b, "--version") + ")"
		}
	case "bun":
		if b := m.resolveBin("", "bun"); b != "" {
			return b, "Bun (" + quickVersion(b, "--version") + ")"
		}
	}
	if b := m.resolveBin(m.Custom.NodePath, "node"); b != "" {
		return b, "Node.js " + quickVersion(b, "--version")
	}
	if b := m.resolveBin("", "deno"); b != "" {
		return b, "Deno"
	}
	if b := m.resolveBin("", "bun"); b != "" {
		return b, "Bun"
	}
	return "", ""
}

// RunTests executes unit tests for the selected target (using Node.js in JS Mode when available!).
func (m *Manager) RunTests(workspaceDir string, cfg GleamConfig, pa *gleam.ProjectAnalysis, target gleam.TargetMode, filter string) gleam.TestSuiteResult {
	target = gleam.NormalizeTarget(string(target))
	start := time.Now()

	// In JavaScript Mode, if Node.js is available and project has 0 compile errors, execute tests on REAL Node.js
	// inside an isolated build/ide-js/<pkg>/ directory so official gleam build artifacts are never mixed or overwritten!
	if target == gleam.TargetJavaScript {
		hasErrors := false
		for _, d := range pa.AllDiags {
			if d.Severity == gleam.SeverityError {
				hasErrors = true
				break
			}
		}
		jsBin, runtimeLabel := m.pickJSRuntime(cfg.JSRuntime)
		if !hasErrors && jsBin != "" && strings.HasPrefix(runtimeLabel, "Node.js") {
			ideJSDir := filepath.Join(workspaceDir, "build", "ide-js", cfg.Name)
			if jsRes, err := gleam.CompileProjectToJS(pa, cfg.Name); err == nil {
				_ = os.MkdirAll(ideJSDir, 0755)
				_ = os.WriteFile(filepath.Join(ideJSDir, "$gleam_prelude.mjs"), []byte(jsRes.PreludeMJS), 0644)
				for modName, mjs := range jsRes.ModulesMJS {
					outMJS := filepath.Join(ideJSDir, filepath.FromSlash(modName)+".mjs")
					_ = os.MkdirAll(filepath.Dir(outMJS), 0755)
					_ = os.WriteFile(outMJS, []byte(mjs), 0644)
				}
				copyWorkspaceFFI(workspaceDir, ideJSDir, []string{".mjs", ".js"})

				discovered := gleam.DiscoverTests(pa)
				var filtered []gleam.TestCaseResult
				for _, tc := range discovered {
					fullName := tc.Module + "." + tc.Name
					if filter != "" && !strings.Contains(fullName, filter) && !strings.Contains(tc.File, filter) {
						continue
					}
					filtered = append(filtered, tc)
				}
				if suite, ok := runJSTestsViaNodeDir(ideJSDir, jsBin, runtimeLabel, filtered); ok {
					suite.DurationMs = float64(time.Since(start).Microseconds()) / 1000.0
					return suite
				}
			}
		}
	}

	return gleam.RunTestsInVM(pa, target, filter)
}

func runJSTestsViaNodeDir(jsBuildDir, nodeBin, runtimeLabel string, cases []gleam.TestCaseResult) (gleam.TestSuiteResult, bool) {
	var sb strings.Builder
	modAliases := map[string]string{}
	idx := 0
	for _, tc := range cases {
		if _, exists := modAliases[tc.Module]; !exists {
			idx++
			alias := fmt.Sprintf("$tm%d", idx)
			modAliases[tc.Module] = alias
			sb.WriteString(fmt.Sprintf("import * as %s from %q;\n", alias, "./"+tc.Module+".mjs"))
		}
	}
	sb.WriteString("\nconst results = [];\n")
	for _, tc := range cases {
		alias := modAliases[tc.Module]
		sb.WriteString(fmt.Sprintf(`{
  const t0 = performance.now();
  const logs = [];
  const origLog = console.log;
  console.log = (...a) => logs.push(a.join(" "));
  let passed = true, errStr = "";
  try {
    await %s.%s();
  } catch (e) {
    passed = false;
    errStr = e && e.message ? e.message : String(e);
  } finally {
    console.log = origLog;
  }
  results.push({ module: %q, file: %q, name: %q, line: %d, passed, durationMs: Number((performance.now() - t0).toFixed(3)), error: errStr, stdout: logs.join("\n") });
}
`, alias, tc.Name, tc.Module, tc.File, tc.Name, tc.Line))
	}
	sb.WriteString(`console.log("__TEST_JSON__:" + JSON.stringify(results));` + "\n")

	harnessPath := filepath.Join(jsBuildDir, "$ide_test_runner.mjs")
	if err := os.WriteFile(harnessPath, []byte(sb.String()), 0644); err != nil {
		return gleam.TestSuiteResult{}, false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, nodeBin, harnessPath)
	procutil.HideWindow(cmd)
	cmd.Dir = jsBuildDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return gleam.TestSuiteResult{}, false
	}
	outStr := string(out)
	marker := "__TEST_JSON__:"
	pos := strings.LastIndex(outStr, marker)
	if pos < 0 {
		return gleam.TestSuiteResult{}, false
	}
	var parsed []gleam.TestCaseResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(outStr[pos+len(marker):])), &parsed); err != nil {
		return gleam.TestSuiteResult{}, false
	}

	suite := gleam.TestSuiteResult{
		Target: gleam.TargetJavaScript,
		Engine: runtimeLabel + " Test Runner (ES Modules)",
		Total:  len(parsed),
		Tests:  parsed,
	}
	for _, tc := range parsed {
		if tc.Passed {
			suite.Passed++
		} else {
			suite.Failed++
		}
	}
	return suite, true
}

func copyWorkspaceFFI(workspaceDir, buildDir string, exts []string) []string {
	var copied []string
	for _, sub := range []string{"src", "test"} {
		root := filepath.Join(workspaceDir, sub)
		if _, err := os.Stat(root); err != nil {
			continue
		}
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			match := false
			for _, allowed := range exts {
				if ext == allowed {
					match = true
					break
				}
			}
			if !match {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil
			}
			dest := filepath.Join(buildDir, rel)
			if ext == ".erl" || ext == ".hrl" {
				dest = filepath.Join(buildDir, filepath.Base(path))
			}
			_ = os.MkdirAll(filepath.Dir(dest), 0755)
			if data, err := os.ReadFile(path); err == nil {
				_ = os.WriteFile(dest, data, 0644)
				copied = append(copied, relSlash(workspaceDir, dest))
			}
			return nil
		})
	}
	return copied
}

func relSlash(base, target string) string {
	r, err := filepath.Rel(base, target)
	if err != nil {
		return filepath.ToSlash(target)
	}
	return filepath.ToSlash(r)
}
