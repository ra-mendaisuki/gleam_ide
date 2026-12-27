package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func doJSONReq(t *testing.T, srv http.Handler, method, path string, body any) map[string]any {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s returned %d: %s", method, path, rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("failed to decode JSON response for %s: %v", path, err)
	}
	return out
}

func TestFullIDEWorkflowDualTargetAndFeatures(t *testing.T) {
	wsDir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.Walk(wsDir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				_ = os.Chmod(p, 0666)
			}
			return nil
		})
	})
	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatalf("NewIDEServer failed: %v", err)
	}

	// 1. Bootstrap State
	state := doJSONReq(t, ide, http.MethodGet, "/api/state", nil)
	cfg := state["config"].(map[string]any)
	if cfg["target"] != "erlang" {
		t.Fatalf("expected initial target 'erlang', got %v", cfg["target"])
	}

	// 2. Run in BEAM Mode
	beamRun := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{"target": "erlang"})
	if beamRun["success"] != true {
		t.Fatalf("BEAM run failed: %v", beamRun)
	}
	beamOut := beamRun["stdout"].(string)
	if !strings.Contains(beamOut, "Active Target : ERLANG") || !strings.Contains(beamOut, "Projected Velocity Score: 32") {
		t.Fatalf("unexpected BEAM stdout:\n%s", beamOut)
	}

	// 3. Switch IDE to JavaScript Mode & Run on real Node.js!
	sw := doJSONReq(t, ide, http.MethodPost, "/api/target", map[string]any{
		"target":                 "javascript",
		"jsRuntime":              "nodejs",
		"typescriptDeclarations": true,
		"activeFile":             "src/gleam_showcase.gleam",
	})
	swCfg := sw["config"].(map[string]any)
	if swCfg["target"] != "javascript" {
		t.Fatalf("expected target switched to javascript, got %v", swCfg["target"])
	}
	if !strings.Contains(sw["gleamToml"].(string), `target = "javascript"`) {
		t.Fatalf("gleam.toml was not updated to javascript:\n%s", sw["gleamToml"])
	}

	jsRun := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{"target": "javascript"})
	if jsRun["success"] != true {
		t.Fatalf("JavaScript run failed: %v", jsRun)
	}
	jsOut := jsRun["stdout"].(string)
	if !strings.Contains(jsOut, "Active Target : JAVASCRIPT") || !strings.Contains(jsOut, "Projected Velocity Score: 32") {
		t.Fatalf("unexpected JavaScript stdout:\n%s", jsOut)
	}

	// 4. Dual-Target Unit Test Comparison (JavaScript/Node.js vs BEAM)
	cmp := doJSONReq(t, ide, http.MethodPost, "/api/test", map[string]any{"compareBoth": true})
	compMap := cmp["comparison"].(map[string]any)
	jsSuite := compMap["javascript"].(map[string]any)
	beamSuite := compMap["beam"].(map[string]any)
	if jsSuite["failed"].(float64) != 0 || jsSuite["passed"].(float64) < 4 {
		t.Fatalf("JS tests failed: %+v", jsSuite)
	}
	if beamSuite["failed"].(float64) != 0 || beamSuite["passed"].(float64) < 4 {
		t.Fatalf("BEAM tests failed: %+v", beamSuite)
	}

	// 5. Language Intelligence: Hover, Autocomplete, Go-to-Definition, References
	hov := doJSONReq(t, ide, http.MethodPost, "/api/intel/hover", map[string]any{
		"file": "src/gleam_showcase.gleam",
		"line": 28,
		"col":  28,
	})
	if hov["hover"] == nil {
		t.Fatalf("expected hover info at task_engine.summarize_sprint")
	}

	comp := doJSONReq(t, ide, http.MethodPost, "/api/intel/complete", map[string]any{
		"file": "src/gleam_showcase.gleam",
		"line": 12,
		"col":  6,
	})
	if len(comp["items"].([]any)) == 0 {
		t.Fatalf("expected non-empty completion items")
	}

	def := doJSONReq(t, ide, http.MethodPost, "/api/intel/definition", map[string]any{
		"file": "src/gleam_showcase.gleam",
		"line": 27,
		"col":  32,
	})
	if def["location"] == nil || def["location"].(map[string]any)["file"] != "src/task_engine.gleam" {
		t.Fatalf("expected cross-file definition in src/task_engine.gleam, got %+v", def)
	}

	localDef := doJSONReq(t, ide, http.MethodPost, "/api/intel/definition", map[string]any{
		"file": "src/gleam_showcase.gleam",
		"line": 28,
		"col":  16,
	})
	if localDef["location"] == nil || localDef["location"].(map[string]any)["file"] != "src/gleam_showcase.gleam" {
		t.Fatalf("expected local variable definition jump, got %+v", localDef)
	}

	// 6. Step Debugger + Watch Eval
	dbg := doJSONReq(t, ide, http.MethodPost, "/api/debug/start", map[string]any{
		"target":      "erlang",
		"stopOnEntry": true,
	})
	if dbg["status"] != "paused" {
		t.Fatalf("expected paused debugger, got %+v", dbg)
	}
	sid := dbg["sessionId"].(string)
	dbg = doJSONReq(t, ide, http.MethodPost, "/api/debug/step", map[string]any{
		"sessionId": sid,
		"action":    "continue",
	})
	if dbg["status"] != "completed" {
		t.Fatalf("expected completed debugger, got %+v", dbg)
	}

	// 7. Gleam REPL & Terminal CLI Emulator
	replRes := doJSONReq(t, ide, http.MethodPost, "/api/repl/eval", map[string]any{
		"input":  "[2, 4, 6] |> list.map(fn(n) { n * 10 }) |> int.sum",
		"target": "javascript",
	})
	if replRes["value"] != "120" {
		t.Fatalf("unexpected REPL result: %+v", replRes)
	}

	termRes := doJSONReq(t, ide, http.MethodPost, "/api/terminal/exec", map[string]any{
		"command": "gleam test --target javascript",
	})
	if termRes["exitCode"].(float64) != 0 || !strings.Contains(termRes["stdout"].(string), "0 failed") {
		t.Fatalf("terminal gleam test failed: %+v", termRes)
	}

	// 8. Workspace Search, Hex Package Manager & Git Init + Commit
	srch := doJSONReq(t, ide, http.MethodPost, "/api/search", map[string]any{"query": "summarize_sprint"})
	if len(srch["matches"].([]any)) < 2 {
		t.Fatalf("expected >= 2 workspace search matches, got %+v", srch)
	}

	catRes := doJSONReq(t, ide, http.MethodGet, "/api/packages/catalog", nil)
	catList := catRes["catalog"].([]any)
	if len(catList) < 15 {
		t.Fatalf("expected >= 15 rich Hex packages in catalog, got %d", len(catList))
	}
	firstPkg := catList[0].(map[string]any)
	if firstPkg["overview"] == "" || firstPkg["exampleCode"] == "" || len(firstPkg["modules"].([]any)) == 0 {
		t.Fatalf("expected rich package overview, modules, and exampleCode, got %+v", firstPkg)
	}

	pkgUpd := doJSONReq(t, ide, http.MethodPost, "/api/packages/update", map[string]any{
		"name":       "gleam_json",
		"constraint": ">= 2.0.0 and < 3.0.0",
	})
	if !strings.Contains(pkgUpd["gleamToml"].(string), "gleam_json") {
		t.Fatalf("expected gleam_json added to gleam.toml")
	}

	doJSONReq(t, ide, http.MethodPost, "/api/git/init", nil)
	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	commitRes := doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{"message": "Initial Gleam Studio commit"})
	gitMap := commitRes["git"].(map[string]any)
	if len(gitMap["recentCommits"].([]any)) == 0 {
		t.Fatalf("expected recent git commit recorded")
	}

	// 9. Format & Persist to src/ synchronization verification
	messySrc := "//// Header\nimport gleam/io\n// comment inside\npub fn helper(){let x=1+2 io.println(\"formatted\")}"
	fmtRes := doJSONReq(t, ide, http.MethodPost, "/api/intel/format", map[string]any{
		"path":    "src/helper_fmt.gleam",
		"content": messySrc,
		"save":    true,
	})
	if fmtRes["saved"] != true {
		t.Fatalf("expected format save=true to persist to src/, got %+v", fmtRes)
	}
	formattedStr := fmtRes["formatted"].(string)
	readBack := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=src/helper_fmt.gleam", nil)
	if readBack["content"].(string) != formattedStr || !strings.Contains(formattedStr, "  let x = 1 + 2\n  io.println(\"formatted\")") {
		t.Fatalf("src file on disk did not match formatted output:\ndisk=%q\nfmt=%q", readBack["content"], formattedStr)
	}
}

func TestMultiFormatFilesPDFCSVJSONAndExeNoFreeze(t *testing.T) {
	wsDir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.Walk(wsDir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				_ = os.Chmod(p, 0666)
			}
			return nil
		})
	})
	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatalf("NewIDEServer failed: %v", err)
	}

	// 1. Copy real running Go test executable as "gleam.exe" (multi-MB Windows PE binary) to verify zero-freeze PE & Hex editing
	selfExe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable failed: %v", err)
	}
	exeBytes, err := os.ReadFile(selfExe)
	if err != nil {
		t.Fatalf("failed reading self executable: %v", err)
	}
	targetExePath := filepath.Join(wsDir, "gleam.exe")
	if err := os.WriteFile(targetExePath, exeBytes, 0644); err != nil {
		t.Fatalf("failed writing test gleam.exe: %v", err)
	}

	exeRead := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=gleam.exe", nil)
	if exeRead["kind"] != "binary" {
		t.Fatalf("expected gleam.exe kind='binary', got %v", exeRead["kind"])
	}
	if exeRead["content"] != "" {
		t.Fatalf("expected gleam.exe content to be empty string (no string buffer freeze), got len=%d", len(exeRead["content"].(string)))
	}
	peInfo, ok := exeRead["pe"].(map[string]any)
	if !ok || peInfo["isPe"] != true {
		t.Fatalf("expected parsed Windows PE header metadata for gleam.exe, got %+v", exeRead["pe"])
	}

	// Paginated Hex Read & In-Place Byte Patch on gleam.exe
	hexSlice := doJSONReq(t, ide, http.MethodGet, "/api/files/hex?path=gleam.exe&offset=0&length=64", nil)
	rawSliceBytes := hexSlice["bytes"].([]any)
	if int(rawSliceBytes[0].(float64)) != 'M' || int(rawSliceBytes[1].(float64)) != 'Z' {
		t.Fatalf("expected MZ DOS header at offset 0..1, got %v %v", rawSliceBytes[0], rawSliceBytes[1])
	}

	doJSONReq(t, ide, http.MethodPost, "/api/files/hex-patch", map[string]any{
		"path": "gleam.exe",
		"patches": []map[string]any{
			{"offset": 60, "value": 0x7E},
		},
	})
	hexVerify := doJSONReq(t, ide, http.MethodGet, "/api/files/hex?path=gleam.exe&offset=56&length=16", nil)
	verifyBytes := hexVerify["bytes"].([]any)
	if int(verifyBytes[4].(float64)) != 0x7E {
		t.Fatalf("expected patched byte 0x7E at offset 60, got 0x%X", int(verifyBytes[4].(float64)))
	}

	// 2. PDF Inspection & Inline Raw Stream Verification
	pdfRead := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=docs/gleam_quickref.pdf", nil)
	if pdfRead["kind"] != "pdf" || pdfRead["pdfPages"].(float64) < 1 {
		t.Fatalf("expected docs/gleam_quickref.pdf kind='pdf' with >=1 page, got %+v", pdfRead)
	}
	rawReq := httptest.NewRequest(http.MethodGet, "/api/files/raw?path=docs/gleam_quickref.pdf", nil)
	rawRec := httptest.NewRecorder()
	ide.ServeHTTP(rawRec, rawReq)
	if rawRec.Code != http.StatusOK || !strings.HasPrefix(rawRec.Header().Get("Content-Type"), "application/pdf") {
		t.Fatalf("expected 200 application/pdf from /api/files/raw, got %d (%s)", rawRec.Code, rawRec.Header().Get("Content-Type"))
	}
	pdfBody := rawRec.Body.String()
	if !strings.HasPrefix(pdfBody, "%PDF-1.4") || !strings.Contains(pdfBody, "%%EOF") {
		t.Fatalf("unexpected raw PDF payload header/footer")
	}

	// 3. CSV Read & Edit Persistence
	csvRead := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=data/sprint_metrics.csv", nil)
	if csvRead["kind"] != "csv" || !strings.Contains(csvRead["content"].(string), "task_id,module,target_mode") {
		t.Fatalf("unexpected CSV read result: %+v", csvRead)
	}
	updatedCSV := csvRead["content"].(string) + "107,hex_inspector,universal,0.11,420000,320,ide_core,Verified\n"
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "data/sprint_metrics.csv",
		"content": updatedCSV,
	})
	csvReadBack := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=data/sprint_metrics.csv", nil)
	if !strings.Contains(csvReadBack["content"].(string), "107,hex_inspector") {
		t.Fatalf("expected updated CSV row persisted on disk")
	}

	// 4. JSON Classification, Pretty-Print Formatting & Invalid JSON Rejection
	jsonRead := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=config/ide_manifest.json", nil)
	if jsonRead["kind"] != "json" {
		t.Fatalf("expected config/ide_manifest.json kind='json', got %v", jsonRead["kind"])
	}
	jsonFmt := doJSONReq(t, ide, http.MethodPost, "/api/intel/format", map[string]any{
		"path":    "config/compact.json",
		"content": `{"alpha":1,"beta":[true,false,null]}`,
		"save":    true,
	})
	if !strings.Contains(jsonFmt["formatted"].(string), "  \"alpha\": 1,\n  \"beta\": [\n    true,") {
		t.Fatalf("unexpected formatted JSON:\n%s", jsonFmt["formatted"])
	}

	// Invalid JSON must be rejected cleanly by /api/intel/format
	badReq := httptest.NewRequest(http.MethodPost, "/api/intel/format", strings.NewReader(`{"path":"config/bad.json","content":"{\"a\": 1,}"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badRec := httptest.NewRecorder()
	ide.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for invalid trailing-comma JSON format, got %d: %s", badRec.Code, badRec.Body.String())
	}
}

func TestGitFullWorkflowHistoryDiffBranchesRemotesPushPull(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git binary not found in PATH")
	}

	cleanChmod := func(dir string) {
		_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				_ = os.Chmod(p, 0666)
			}
			return nil
		})
	}

	wsDir := t.TempDir()
	remoteParent := t.TempDir()
	remoteBareDir := filepath.Join(remoteParent, "origin.git")
	cloneDestDir := filepath.Join(t.TempDir(), "cloned_workspace")
	t.Cleanup(func() {
		cleanChmod(wsDir)
		cleanChmod(remoteParent)
		cleanChmod(cloneDestDir)
	})

	// Create a real bare remote Git repository served over Smart HTTP (git http-backend)
	// to exercise remotes, push, fetch, pull, and clone end-to-end without MSYS sh.exe!
	if out, err := exec.Command(gitBin, "init", "--bare", remoteBareDir).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare failed: %v (%s)", err, string(out))
	}
	_, _ = exec.Command(gitBin, "-C", remoteBareDir, "symbolic-ref", "HEAD", "refs/heads/main").CombinedOutput()
	if out, err := exec.Command(gitBin, "-C", remoteBareDir, "config", "http.receivepack", "true").CombinedOutput(); err != nil {
		t.Fatalf("git config http.receivepack failed: %v (%s)", err, string(out))
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("GCM_INTERACTIVE", "never")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "credential.helper")
	t.Setenv("GIT_CONFIG_VALUE_0", "")

	gitHTTPSrv := httptest.NewServer(&cgi.Handler{
		Path:   gitBin,
		Args:   []string{"http-backend"},
		Dir:    remoteParent,
		Stderr: io.Discard,
		Env: []string{
			"GIT_PROJECT_ROOT=" + filepath.ToSlash(remoteParent),
			"GIT_HTTP_EXPORT_ALL=1",
		},
		InheritEnv: []string{"SYSTEMROOT", "SystemRoot", "WINDIR", "PATH", "TEMP", "TMP", "USERPROFILE"},
	})
	defer func() {
		gitHTTPSrv.CloseClientConnections()
		gitHTTPSrv.Close()
	}()
	remoteURL := gitHTTPSrv.URL + "/origin.git"

	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatalf("NewIDEServer failed: %v", err)
	}

	// 1. Initialize repository & configure local author via GUI API
	initRes := doJSONReq(t, ide, http.MethodPost, "/api/git/init", map[string]any{"defaultBranch": "main"})
	gitSt := initRes["git"].(map[string]any)
	if gitSt["isRepo"] != true {
		t.Fatalf("expected isRepo=true after /api/git/init, got %+v", gitSt)
	}
	primaryBranch := gitSt["branch"].(string)

	cfgRes := doJSONReq(t, ide, http.MethodPost, "/api/git/config", map[string]any{
		"userName":  "Gleam Studio Tester",
		"userEmail": "tester@gleam-studio.local",
	})
	repoInfo := cfgRes["git"].(map[string]any)["repo"].(map[string]any)
	if repoInfo["userName"] != "Gleam Studio Tester" || repoInfo["userEmail"] != "tester@gleam-studio.local" {
		t.Fatalf("unexpected git user config: %+v", repoInfo)
	}

	// 2. Stage all & create initial commit
	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	c1Res := doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{
		"message": "Initial project baseline",
	})
	commitsAfterC1 := c1Res["git"].(map[string]any)["recentCommits"].([]any)
	if len(commitsAfterC1) != 1 {
		t.Fatalf("expected 1 commit after initial commit, got %d", len(commitsAfterC1))
	}
	firstCommitHash := commitsAfterC1[0].(map[string]any)["fullHash"].(string)

	// 3. Modify an existing Gleam source file AND create an untracked file; verify working-tree diff & commit history code diff!
	origFile := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=src/gleam_showcase.gleam", nil)["content"].(string)
	modifiedFile := origFile + "\npub fn git_history_probe() -> Int {\n  42\n}\n"
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/gleam_showcase.gleam",
		"content": modifiedFile,
	})
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/untracked_note.gleam",
		"content": "pub const version_label = \"v2\"\n",
	})

	// Untracked diff should synthesize '+' lines cleanly
	untrackedDiff := doJSONReq(t, ide, http.MethodGet, "/api/git/diff?path=src/untracked_note.gleam&staged=false", nil)
	if !strings.Contains(untrackedDiff["diff"].(string), "+pub const version_label = \"v2\"") {
		t.Fatalf("expected synthesized + diff for untracked file, got:\n%s", untrackedDiff["diff"])
	}

	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{
		"message": "Add git_history_probe and untracked_note",
	})

	// 4. Inspect commit history (/api/git/log) and exact per-commit code changes (/api/git/show & /api/git/file-at)
	logRes := doJSONReq(t, ide, http.MethodGet, "/api/git/log?ref=--all&limit=20", nil)
	logCommits := logRes["commits"].([]any)
	if len(logCommits) < 2 {
		t.Fatalf("expected >= 2 commits in /api/git/log, got %d", len(logCommits))
	}
	latestLogEntry := logCommits[0].(map[string]any)
	secondCommitHash := latestLogEntry["fullHash"].(string)
	if latestLogEntry["filesChanged"].(float64) != 2 || latestLogEntry["additions"].(float64) < 4 || latestLogEntry["shortDate"] == "" {
		t.Fatalf("expected /api/git/log entry to include filesChanged=2, additions>=4, and shortDate, got %+v", latestLogEntry)
	}

	showRes := doJSONReq(t, ide, http.MethodGet, "/api/git/show?hash="+url.QueryEscape(secondCommitHash), nil)
	if showRes["subject"] != "Add git_history_probe and untracked_note" {
		t.Fatalf("unexpected commit subject: %v", showRes["subject"])
	}
	if showRes["totalAdditions"].(float64) < 4 {
		t.Fatalf("expected totalAdditions >= 4, got %v", showRes["totalAdditions"])
	}
	changedFiles := showRes["files"].([]any)
	if len(changedFiles) != 2 {
		t.Fatalf("expected 2 changed files in second commit, got %d", len(changedFiles))
	}
	foundProbePatch := false
	for _, rawF := range changedFiles {
		fm := rawF.(map[string]any)
		if fm["path"] == "src/gleam_showcase.gleam" && strings.Contains(fm["patch"].(string), "+pub fn git_history_probe() -> Int {") {
			foundProbePatch = true
		}
	}
	if !foundProbePatch {
		t.Fatalf("expected per-file patch in /api/git/show to contain '+pub fn git_history_probe() -> Int {', got %+v", changedFiles)
	}

	// Historical file snapshot at first commit must NOT contain git_history_probe
	snapRes := doJSONReq(t, ide, http.MethodGet, "/api/git/file-at?hash="+url.QueryEscape(firstCommitHash)+"&path=src/gleam_showcase.gleam", nil)
	if strings.Contains(snapRes["content"].(string), "git_history_probe") {
		t.Fatalf("expected historical snapshot at first commit not to contain second commit's function")
	}

	// 5. Branch creation, rename, commit, merge back into primary branch, and delete feature branch
	doJSONReq(t, ide, http.MethodPost, "/api/git/checkout", map[string]any{
		"branch": "feature/draft-gui",
		"create": true,
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/branch", map[string]any{
		"action":  "rename",
		"branch":  "feature/draft-gui",
		"newName": "feature/branch-gui-test",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/feature_mod.gleam",
		"content": "pub fn feature_flag() -> Bool {\n  True\n}\n",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{"message": "Implement feature_mod on branch"})

	doJSONReq(t, ide, http.MethodPost, "/api/git/checkout", map[string]any{
		"branch": primaryBranch,
		"create": false,
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/branch", map[string]any{
		"action": "merge",
		"branch": "feature/branch-gui-test",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/branch", map[string]any{
		"action": "delete",
		"branch": "feature/branch-gui-test",
	})

	// 6. Stash (push, show, pop), Discard, Tag (create/delete), Revert, and Remote CRUD (add/set-url/rename/remove)
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/stash_temp.gleam",
		"content": "pub const temp_val = 99\n",
	})
	stashPush := doJSONReq(t, ide, http.MethodPost, "/api/git/stash", map[string]any{
		"action":           "push",
		"message":          "WIP stash test",
		"includeUntracked": true,
	})
	if len(stashPush["git"].(map[string]any)["stashes"].([]any)) != 1 {
		t.Fatalf("expected 1 stash entry after push")
	}
	stashShow := doJSONReq(t, ide, http.MethodPost, "/api/git/stash", map[string]any{
		"action": "show",
		"ref":    "stash@{0}",
	})
	if !strings.Contains(stashShow["output"].(string), "stash_temp.gleam") {
		t.Fatalf("expected stash show diff to mention stash_temp.gleam, got: %s", stashShow["output"])
	}
	stashPop := doJSONReq(t, ide, http.MethodPost, "/api/git/stash", map[string]any{
		"action": "pop",
		"ref":    "stash@{0}",
	})
	if len(stashPop["git"].(map[string]any)["stashes"].([]any)) != 0 {
		t.Fatalf("expected 0 stash entries after pop")
	}
	doJSONReq(t, ide, http.MethodPost, "/api/git/discard", map[string]any{
		"path":      "src/stash_temp.gleam",
		"untracked": true,
	})

	// Tag create -> delete -> create release tag
	doJSONReq(t, ide, http.MethodPost, "/api/git/tag", map[string]any{
		"action": "create",
		"name":   "v0.0.1-temp",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/tag", map[string]any{
		"action": "delete",
		"name":   "v0.0.1-temp",
	})
	tagRes := doJSONReq(t, ide, http.MethodPost, "/api/git/tag", map[string]any{
		"action":  "create",
		"name":    "v0.1.0",
		"message": "First tagged release",
	})
	if len(tagRes["git"].(map[string]any)["tags"].([]any)) != 1 {
		t.Fatalf("expected 1 git tag created")
	}

	// Commit & Revert verification
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/revert_me.gleam",
		"content": "pub const bad_change = 1\n",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	revCommitRes := doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{"message": "Temporary bad commit"})
	badCommitHash := revCommitRes["git"].(map[string]any)["recentCommits"].([]any)[0].(map[string]any)["fullHash"].(string)
	revRes := doJSONReq(t, ide, http.MethodPost, "/api/git/revert", map[string]any{"hash": badCommitHash})
	latestSubj := revRes["git"].(map[string]any)["recentCommits"].([]any)[0].(map[string]any)["subject"].(string)
	if !strings.Contains(latestSubj, "Revert") {
		t.Fatalf("expected revert commit subject, got %q", latestSubj)
	}

	// Remote management CRUD (add -> set-url -> rename -> remove -> add origin)
	doJSONReq(t, ide, http.MethodPost, "/api/git/remote", map[string]any{
		"action": "add",
		"name":   "temp_rem",
		"url":    "https://example.com/old.git",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/remote", map[string]any{
		"action": "set-url",
		"name":   "temp_rem",
		"url":    "https://example.com/new.git",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/remote", map[string]any{
		"action":  "rename",
		"name":    "temp_rem",
		"newName": "upstream_test",
	})
	doJSONReq(t, ide, http.MethodPost, "/api/git/remote", map[string]any{
		"action": "remove",
		"name":   "upstream_test",
	})
	remRes := doJSONReq(t, ide, http.MethodPost, "/api/git/remote", map[string]any{
		"action": "add",
		"name":   "origin",
		"url":    remoteURL,
	})
	remotes := remRes["git"].(map[string]any)["remotes"].([]any)
	if len(remotes) != 1 || remotes[0].(map[string]any)["name"] != "origin" {
		t.Fatalf("expected origin remote registered, got %+v", remotes)
	}

	// 7. Real HTTP Push (with automatic -u tracking & tags), Fetch, Pull, and Clone!
	pushRes := doJSONReq(t, ide, http.MethodPost, "/api/git/push", map[string]any{
		"remote":      "origin",
		"branch":      primaryBranch,
		"setUpstream": true,
		"pushTags":    true,
	})
	pushedRepo := pushRes["git"].(map[string]any)["repo"].(map[string]any)
	if pushedRepo["upstream"] != "origin/"+primaryBranch {
		t.Fatalf("expected upstream 'origin/%s' after push, got %+v", primaryBranch, pushedRepo)
	}

	doJSONReq(t, ide, http.MethodPost, "/api/git/fetch", map[string]any{"remote": "origin", "prune": true})
	doJSONReq(t, ide, http.MethodPost, "/api/git/pull", map[string]any{"remote": "origin", "branch": primaryBranch})

	cloneState := doJSONReq(t, ide, http.MethodPost, "/api/git/clone", map[string]any{
		"url":     remoteURL,
		"destDir": cloneDestDir,
	})
	clonedGit := cloneState["git"].(map[string]any)
	if clonedGit["isRepo"] != true {
		t.Fatalf("expected cloned workspace to be an active git repo")
	}
	featRead := doJSONReq(t, ide, http.MethodGet, "/api/files/read?path=src/feature_mod.gleam", nil)
	if !strings.Contains(featRead["content"].(string), "pub fn feature_flag()") {
		t.Fatalf("expected merged feature_mod.gleam present in cloned repository")
	}
}

func TestWorkspaceBrowseAndOpenFromIDEBaseDir(t *testing.T) {
	ideHome := t.TempDir()
	initialWS := filepath.Join(ideHome, "demo_project")
	siblingGleam := filepath.Join(ideHome, "another_gleam_app")
	plainDocsDir := filepath.Join(ideHome, "plain_json_folder")

	if err := os.MkdirAll(filepath.Join(siblingGleam, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siblingGleam, "gleam.toml"), []byte("name = \"another_gleam_app\"\nversion = \"0.1.0\"\ntarget = \"javascript\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(siblingGleam, "src", "another_gleam_app.gleam"), []byte("pub fn greet() -> String {\n  \"hi\"\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(plainDocsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plainDocsDir, "config.json"), []byte("{\n  \"ok\": true\n}\n"), 0644); err != nil {
		t.Fatal(err)
	}

	ide, err := NewIDEServer(initialWS)
	if err != nil {
		t.Fatalf("NewIDEServer failed: %v", err)
	}
	// Simulate gleam-ide.exe being stored in ideHome
	ide.IDEBaseDir = ideHome

	// 1. Native desktop PickFolder must receive ide.IDEBaseDir as its starting directory (not initialWS)!
	var capturedStartDir string
	ide.Desktop.IsNativeDesktop = true
	ide.Desktop.PickFolder = func(initialDir string) (string, error) {
		capturedStartDir = initialDir
		return siblingGleam, nil
	}

	pickRes := doJSONReq(t, ide, http.MethodPost, "/api/desktop/pick-folder", map[string]any{})
	if !strings.EqualFold(filepath.Clean(capturedStartDir), filepath.Clean(ideHome)) {
		t.Fatalf("expected PickFolder to start at IDEBaseDir %q, got %q", ideHome, capturedStartDir)
	}
	if !strings.EqualFold(filepath.Clean(pickRes["path"].(string)), filepath.Clean(siblingGleam)) {
		t.Fatalf("unexpected picked path: %v", pickRes["path"])
	}

	// 2. /api/workspace/browse with empty path must browse starting from IDEBaseDir
	browseRes := doJSONReq(t, ide, http.MethodPost, "/api/workspace/browse", map[string]any{})
	if !strings.EqualFold(filepath.Clean(browseRes["currentDir"].(string)), filepath.Clean(ideHome)) {
		t.Fatalf("expected /api/workspace/browse default currentDir=%q, got %q", ideHome, browseRes["currentDir"])
	}
	dirs := browseRes["directories"].([]any)
	foundSibling := false
	for _, rawD := range dirs {
		dm := rawD.(map[string]any)
		if dm["name"] == "another_gleam_app" && dm["hasGleamToml"] == true {
			foundSibling = true
		}
	}
	if !foundSibling {
		t.Fatalf("expected another_gleam_app with hasGleamToml=true in browse list: %+v", dirs)
	}

	// 3. /api/workspace/open switches cleanly to siblingGleam
	openGleam := doJSONReq(t, ide, http.MethodPost, "/api/workspace/open", map[string]any{"path": siblingGleam})
	if !strings.EqualFold(filepath.Clean(openGleam["workspaceDir"].(string)), filepath.Clean(siblingGleam)) {
		t.Fatalf("expected workspaceDir=%q, got %q", siblingGleam, openGleam["workspaceDir"])
	}
	if openGleam["defaultFile"] != "src/another_gleam_app.gleam" {
		t.Fatalf("expected defaultFile='src/another_gleam_app.gleam', got %v", openGleam["defaultFile"])
	}

	// 4. Opening an existing non-Gleam folder must NOT pollute it with demo gleam.toml / src/gleam_showcase.gleam
	openPlain := doJSONReq(t, ide, http.MethodPost, "/api/workspace/open", map[string]any{"path": plainDocsDir})
	if _, statErr := os.Stat(filepath.Join(plainDocsDir, "gleam.toml")); statErr == nil {
		t.Fatalf("expected plain non-Gleam directory NOT to have demo gleam.toml injected")
	}
	if openPlain["defaultFile"] != "config.json" {
		t.Fatalf("expected existing 'config.json' selected as defaultFile, got %v", openPlain["defaultFile"])
	}

	// 5. Creating a new project without specifying parent creates it inside IDEBaseDir
	newProj := doJSONReq(t, ide, http.MethodPost, "/api/project/new", map[string]any{
		"name":     "created_in_ide_dir",
		"template": "cross_platform",
	})
	expectedNewDir := filepath.Join(ideHome, "created_in_ide_dir")
	if !strings.EqualFold(filepath.Clean(newProj["workspaceDir"].(string)), filepath.Clean(expectedNewDir)) {
		t.Fatalf("expected new project created in IDEBaseDir (%q), got %q", expectedNewDir, newProj["workspaceDir"])
	}
}

func TestNoUnhiddenExecCommandsInProductionCode(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	err := filepath.Walk(repoRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, rErr := filepath.Rel(repoRoot, path)
		if rErr != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if strings.HasPrefix(relSlash, "internal/procutil/") || strings.HasPrefix(relSlash, "tools/") {
			return nil
		}

		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatal(readErr)
		}
		lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
		for idx, ln := range lines {
			if !strings.Contains(ln, "exec.Command") {
				continue
			}
			// Intentional OS GUI window launches (Explorer / browser fallback) are GUI apps, not CLI terminals
			if strings.Contains(ln, `"explorer.exe"`) || strings.Contains(ln, `"rundll32"`) || strings.Contains(ln, `"open"`) || strings.Contains(ln, `"xdg-open"`) {
				continue
			}
			// Any CLI exec.Command/CommandContext must call procutil.HideWindow within the next 4 lines!
			hasHide := false
			end := idx + 5
			if end > len(lines) {
				end = len(lines)
			}
			for j := idx; j < end; j++ {
				if strings.Contains(lines[j], "procutil.HideWindow(") {
					hasHide = true
					break
				}
			}
			if !hasHide {
				t.Fatalf("unhidden CLI subprocess found at %s:%d (%s) — use procutil.CommandContext or procutil.HideWindow to prevent terminal window flicker on Windows", relSlash, idx+1, strings.TrimSpace(ln))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func buildMockHexTarball(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var innerGz bytes.Buffer
	gzw := gzip.NewWriter(&innerGz)
	innerTw := tar.NewWriter(gzw)
	for name, content := range files {
		data := []byte(content)
		if err := innerTw.WriteHeader(&tar.Header{
			Name: name,
			Mode: 0644,
			Size: int64(len(data)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := innerTw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := innerTw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatal(err)
	}

	var outer bytes.Buffer
	outerTw := tar.NewWriter(&outer)
	verBytes := []byte("3")
	_ = outerTw.WriteHeader(&tar.Header{Name: "VERSION", Mode: 0644, Size: int64(len(verBytes))})
	_, _ = outerTw.Write(verBytes)

	gzBytes := innerGz.Bytes()
	if err := outerTw.WriteHeader(&tar.Header{
		Name: "contents.tar.gz",
		Mode: 0644,
		Size: int64(len(gzBytes)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := outerTw.Write(gzBytes); err != nil {
		t.Fatal(err)
	}
	if err := outerTw.Close(); err != nil {
		t.Fatal(err)
	}
	return outer.Bytes()
}

func TestHexPackageSyncAndDynamicExternalLibraryAdaptation(t *testing.T) {
	stdlibTar := buildMockHexTarball(t, map[string]string{
		"gleam.toml": "name = \"gleam_stdlib\"\nversion = \"0.99.0\"\n",
		"src/gleam/list.gleam": `//// Latest gleam_stdlib v0.99.0 list module
@external(
  javascript,
  "../gleam_stdlib.mjs",
  "map",
)
pub fn map(list: List(a), with fun: fn(a) -> b) -> List(b)

/// Newly added future gleam_stdlib API
pub fn sliding_pairs_2027(items: List(a)) -> List(#(a, a)) {
  case items {
    [a, b, ..] -> [#(a, b)]
    _ -> []
  }
}
`,
	})

	futureUITar := buildMockHexTarball(t, map[string]string{
		"gleam.toml": "name = \"future_ui\"\nversion = \"2.4.0\"\n\n[dependencies]\ngleam_stdlib = \">= 0.60.0 and < 2.0.0\"\n",
		"src/future_ui/island.gleam": `//// Modern external UI package using latest Gleam v1.17+ syntax
pub type Island {
  Island(id: String, hydrate: Bool)
}

pub fn mount(id: String) -> Island {
  let hydrate = True
  let node = Island(id:, hydrate:)
  node |> echo as "mounted-island"
}

pub fn decode_header(raw: BitArray) -> Result(String, Nil) {
  case raw {
    <<"UI":utf8, _ver:8, _rest:bits>> -> Ok("valid")
    _ -> Error(Nil)
  }
}
`,
	})

	hexSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/packages/gleam_stdlib":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"gleam_stdlib","releases":[{"version":"0.60.0"},{"version":"0.99.0"}]}`))
		case "/api/packages/future_ui":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"name":"future_ui","releases":[{"version":"2.1.0"},{"version":"2.4.0"}]}`))
		case "/tarballs/gleam_stdlib-0.99.0.tar":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(stdlibTar)
		case "/tarballs/future_ui-2.4.0.tar":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(futureUITar)
		default:
			http.NotFound(w, r)
		}
	}))
	defer hexSrv.Close()

	sharedHexCache := t.TempDir()
	wsDir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.Walk(wsDir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				_ = os.Chmod(p, 0666)
			}
			return nil
		})
	})
	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	ide.tc.HexAPIBaseURL = hexSrv.URL
	ide.tc.HexRepoBaseURL = hexSrv.URL
	ide.tc.HexCacheDir = sharedHexCache
	ide.ws.ExternalCacheDir = sharedHexCache

	// Add external dependency future_ui to gleam.toml and write code using brand-new APIs from both gleam_stdlib v0.99.0 & future_ui v2.4.0
	doJSONReq(t, ide, http.MethodPost, "/api/packages/update", map[string]any{
		"name":       "future_ui",
		"constraint": ">= 2.0.0 and < 3.0.0",
		"dev":        false,
		"remove":     false,
	})

	appSrc := `import future_ui/island
import gleam/list

pub fn render_app() -> Bool {
  let pairs = list.sliding_pairs_2027([10, 20, 30])
  let widget = island.mount("hero")
  let _ = pairs
  widget.hydrate
}
`
	preWrite := doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/app.gleam",
		"content": appSrc,
	})
	if len(preWrite["diagnostics"].([]any)) == 0 {
		t.Fatalf("expected missing module/member diagnostics before Hex sync")
	}

	// Sync latest external libraries via POST /api/packages/sync
	syncRes := doJSONReq(t, ide, http.MethodPost, "/api/packages/sync", map[string]any{
		"upgradeLatest": true,
	})
	if syncRes["ok"] != true {
		t.Fatalf("expected /api/packages/sync ok=true, got: %+v", syncRes)
	}
	if diags, _ := syncRes["diagnostics"].([]any); len(diags) != 0 {
		t.Fatalf("expected 0 diagnostics immediately after Hex sync adapted latest gleam_stdlib & future_ui, got: %+v", diags)
	}

	// Verify import path autocomplete now includes `future_ui/island`
	compRes := doJSONReq(t, ide, http.MethodPost, "/api/intel/complete", map[string]any{
		"file": "src/app.gleam",
		"line": 1,
		"col":  14,
	})
	foundImportComp := false
	for _, rawIt := range compRes["items"].([]any) {
		it := rawIt.(map[string]any)
		if it["label"] == "future_ui/island" {
			foundImportComp = true
		}
	}
	if !foundImportComp {
		t.Fatalf("expected import completion to suggest synced external module future_ui/island, got: %+v", compRes["items"])
	}

	// Verify Go-To-Definition jumps directly into the synced external library source
	defRes := doJSONReq(t, ide, http.MethodPost, "/api/intel/definition", map[string]any{
		"file": "src/app.gleam",
		"line": 6,
		"col":  23,
	})
	loc, _ := defRes["location"].(map[string]any)
	if loc == nil || loc["file"] != "build/packages/future_ui/src/future_ui/island.gleam" {
		t.Fatalf("expected definition jump to synced package file, got: %+v", defRes)
	}

	// Verify second brand-new workspace automatically inherits cached gleam_stdlib v0.99.0 & future_ui v2.4.0 offline in 0ms!
	wsDir2 := t.TempDir()
	_ = os.MkdirAll(filepath.Join(wsDir2, "src"), 0755)
	_ = os.WriteFile(filepath.Join(wsDir2, "gleam.toml"), []byte("name = \"second_ws\"\nversion = \"0.1.0\"\n\n[dependencies]\ngleam_stdlib = \">= 0.44.0 and < 2.0.0\"\nfuture_ui = \">= 2.0.0 and < 3.0.0\"\n"), 0644)
	_ = os.WriteFile(filepath.Join(wsDir2, "src", "second_ws.gleam"), []byte(appSrc), 0644)

	ide2, err := NewIDEServer(wsDir2)
	if err != nil {
		t.Fatal(err)
	}
	ide2.ws.ExternalCacheDir = sharedHexCache
	ide2.ws.InvalidatePackageCache()

	an2 := doJSONReq(t, ide2, http.MethodPost, "/api/intel/analyze", map[string]any{
		"activeFile": "src/second_ws.gleam",
	})
	if diags2 := an2["diagnostics"].([]any); len(diags2) != 0 {
		t.Fatalf("expected second workspace to auto-adapt from global Hex cache with 0 diagnostics, got: %+v", diags2)
	}
	// Reading the virtual cached external library file via /api/files/read must succeed even without build/packages in wsDir2!
	virtRead := doJSONReq(t, ide2, http.MethodGet, "/api/files/read?path=build/packages/future_ui/src/future_ui/island.gleam", nil)
	if !strings.Contains(virtRead["content"].(string), "pub fn mount") {
		t.Fatalf("expected virtual global cache read of island.gleam to succeed, got: %+v", virtRead)
	}
}

func TestTabContextMenuAndDualPaneSplitEditorEmbeddedUI(t *testing.T) {
	ide, err := NewIDEServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	fetchAsset := func(path string) string {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		ide.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	indexHTML := fetchAsset("/")
	for _, elemID := range []string{
		`id="leftEditorGroup"`,
		`id="secondaryEditorPane"`,
		`id="secondaryTabsBar"`,
		`id="secondaryTextarea"`,
		`id="secondaryGutter"`,
		`id="btnSwapLeftRight"`,
		`id="btnSwapSplitPanes"`,
		`id="leftSplitDropOverlay"`,
		`id="rightSplitDropOverlay"`,
	} {
		if !strings.Contains(indexHTML, elemID) {
			t.Fatalf("expected embedded index.html to contain dual-pane split element %s", elemID)
		}
	}

	appJS := fetchAsset("/app.js")
	for _, menuLabel := range []string{
		`"▶ このファイルを実行 (Run)"`,
		`"閉じる"`,
		`"他を閉じる"`,
		`"右のタブを閉じる"`,
		`"左のタブを閉じる"`,
		`"保存したものを閉じる"`,
		`"すべて閉じる"`,
		`"閉じたタブを再度開く"`,
		`"右側に分割して開く (左右2画面)"`,
		`"下側に分割して開く (上下2画面)"`,
		`"右側のエディターへ移動"`,
		`"左右のエディターを入れ替える (左 ⇄ 右)"`,
	} {
		if !strings.Contains(appJS, menuLabel) {
			t.Fatalf("expected embedded app.js to contain VS Code tab context menu item %s", menuLabel)
		}
	}
}

func TestRunSpecificFileViaRightClickWorkflow(t *testing.T) {
	ide, err := NewIDEServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. Secondary Gleam module with its own `pub fn main()` — right-click Run must execute THIS file, not project main!
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path": "src/sub/worker_task.gleam",
		"content": `import gleam/io

pub fn main() {
  io.println("RAN_SPECIFIC_WORKER_TASK")
}
`,
	})

	runBeam := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
		"target":   "erlang",
		"filePath": "src/sub/worker_task.gleam",
	})
	if runBeam["success"] != true || !strings.Contains(runBeam["stdout"].(string), "RAN_SPECIFIC_WORKER_TASK") {
		t.Fatalf("expected BEAM file run of src/sub/worker_task.gleam to output RAN_SPECIFIC_WORKER_TASK, got: %+v", runBeam)
	}

	runJS := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
		"target":   "javascript",
		"filePath": "src/sub/worker_task.gleam",
	})
	if runJS["success"] != true || !strings.Contains(runJS["stdout"].(string), "RAN_SPECIFIC_WORKER_TASK") {
		t.Fatalf("expected JS file run of src/sub/worker_task.gleam to output RAN_SPECIFIC_WORKER_TASK, got: %+v", runJS)
	}

	// 2. Newly created Gleam file with zero-arg `pub fn hello()` (no `main()`) — right-click Run resolves & runs `hello()`!
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path": "src/new_module.gleam",
		"content": `import gleam/io

pub fn hello() -> String {
  io.println("HELLO_ZERO_ARG_FN")
  "done"
}
`,
	})
	runHello := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
		"target":   "erlang",
		"filePath": "src/new_module.gleam",
	})
	if runHello["success"] != true || !strings.Contains(runHello["stdout"].(string), "HELLO_ZERO_ARG_FN") {
		t.Fatalf("expected file run of zero-arg pub fn hello() to succeed, got: %+v", runHello)
	}

	// 3. Gleam test file `test/custom_unit_test.gleam` — right-click Run executes the tests inside that file!
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path": "test/custom_unit_test.gleam",
		"content": `import gleeunit/should

pub fn quick_math_test() {
  should.equal(20 + 22, 42)
}
`,
	})
	runTestFile := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
		"target":   "erlang",
		"filePath": "test/custom_unit_test.gleam",
	})
	if runTestFile["success"] != true || !strings.Contains(runTestFile["stdout"].(string), "quick_math_test") {
		t.Fatalf("expected file run on test/custom_unit_test.gleam to execute its tests, got: %+v", runTestFile)
	}

	// 4. Direct .mjs script file run (when node is installed)
	if _, lookErr := exec.LookPath("node"); lookErr == nil {
		doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
			"path":    "src/quick_script.mjs",
			"content": "console.log('DIRECT_MJS_OK');\n",
		})
		runMJS := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
			"filePath": "src/quick_script.mjs",
		})
		if runMJS["success"] != true || !strings.Contains(runMJS["stdout"].(string), "DIRECT_MJS_OK") {
			t.Fatalf("expected direct .mjs file run to output DIRECT_MJS_OK, got: %+v", runMJS)
		}
	}
}

func TestVSCodeDisplayAreaEditingAndViewportMovementEmbeddedUI(t *testing.T) {
	ide, err := NewIDEServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fetchAsset := func(path string) string {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		ide.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: HTTP %d", path, rec.Code)
		}
		return rec.Body.String()
	}

	indexHTML := fetchAsset("/")
	for _, elemID := range []string{
		`id="btnCustomizeLayout"`,
		`id="btnSplitOrientation"`,
		`id="btnMaximizeEditor"`,
		`id="btnSyncScrollToggle"`,
		`id="btnSecSplitOrientation"`,
		`id="btnMaximizeSecondaryGroup"`,
		`id="secondaryMinimapCanvas"`,
		`id="rightSplitDropLabel"`,
	} {
		if !strings.Contains(indexHTML, elemID) {
			t.Fatalf("expected embedded index.html to contain VS Code layout/viewport control %s", elemID)
		}
	}

	stylesCSS := fetchAsset("/styles.css")
	for _, cssToken := range []string{
		`.code-input::-webkit-scrollbar`,
		`#leftSidebarResizer.edge-collapsed`,
		`#rightInspectorResizer.edge-collapsed`,
		`#bottomPanelResizer.edge-collapsed`,
		`.editors-split.split-vertical`,
		`.editors-split.group-max-left`,
		`.editors-split.group-max-right`,
		`.split-drop-overlay.zone-left`,
		`.split-drop-overlay.zone-right`,
		`.split-drop-overlay.zone-top`,
		`.split-drop-overlay.zone-bottom`,
		`.split-drop-overlay.zone-center`,
	} {
		if !strings.Contains(stylesCSS, cssToken) {
			t.Fatalf("expected embedded styles.css to contain VS Code sash/layout selector %s", cssToken)
		}
	}

	appJS := fetchAsset("/app.js")
	for _, jsToken := range []string{
		`function bindPointerSash(`,
		`setPointerCapture(`,
		`function computeMinimapMetrics(`,
		`function bindVSCodeMinimapSlider(`,
		`function computeCompassDropZone(`,
		`function executeCompassDrop(`,
		`function splitEditorInDirection(`,
		`function toggleSplitOrientation(`,
		`function toggleMaximizeEditorArea(`,
		`function toggleSyncSplitScroll(`,
		`function openCustomizeLayoutMenu(`,
		`function bindTabBarWheelHorizontalScroll(`,
		`function clampPanelsToViewport(`,
	} {
		if !strings.Contains(appJS, jsToken) {
			t.Fatalf("expected embedded app.js to contain VS Code viewport/layout engine %s", jsToken)
		}
	}
}

func TestGitHeavyRepoBinaryAndLargeDiffSafetyNoCrash(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	wsDir := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.Walk(wsDir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				_ = os.Chmod(p, 0666)
			}
			return nil
		})
	})
	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatal(err)
	}

	doJSONReq(t, ide, http.MethodPost, "/api/git/init", map[string]any{"defaultBranch": "main"})
	doJSONReq(t, ide, http.MethodPost, "/api/git/config", map[string]any{
		"userName":  "Stress Tester",
		"userEmail": "stress@gleam-studio.local",
	})

	// 1. Write a large simulated PE binary (.exe) + 25 source files + a 2,400-line file
	bigExe := make([]byte, 2500*1024) // 2.5 MB binary (> core.bigFileThreshold=2m)
	bigExe[0], bigExe[1] = 'M', 'Z'
	for i := 64; i < len(bigExe); i += 17 {
		bigExe[i] = byte(i % 251)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "app_binary.exe"), bigExe, 0644); err != nil {
		t.Fatal(err)
	}

	var hugeSrc strings.Builder
	for i := 1; i <= 2400; i++ {
		fmt.Fprintf(&hugeSrc, "pub fn generated_fn_%d() -> Int { %d }\n", i, i)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "src", "huge_generated.gleam"), []byte(hugeSrc.String()), 0644); err != nil {
		t.Fatal(err)
	}
	for fIdx := 0; fIdx < 24; fIdx++ {
		p := filepath.Join(wsDir, "src", fmt.Sprintf("batch_mod_%02d.gleam", fIdx))
		content := fmt.Sprintf("pub fn val_%d() -> Int {\n  %d\n}\n", fIdx, fIdx*10)
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	doJSONReq(t, ide, http.MethodPost, "/api/git/stage", map[string]any{"all": true})
	commitRes := doJSONReq(t, ide, http.MethodPost, "/api/git/commit", map[string]any{
		"message": "Heavy commit with 2.5MB exe + 2,400-line module + 24 files",
	})
	commits := commitRes["git"].(map[string]any)["recentCommits"].([]any)
	heavyHash := commits[0].(map[string]any)["fullHash"].(string)

	// 2. Simulate a broken remote ref left behind by an unexpected OS crash (.git/refs/remotes/origin/broken)
	brokenRefDir := filepath.Join(wsDir, ".git", "refs", "remotes", "origin")
	if err := os.MkdirAll(brokenRefDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(brokenRefDir, "broken"), []byte("deadbeefdeadbeefdeadbeefdeadbeefdeadbeef\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// 3. Create an untracked binary .exe in working tree to verify working-tree diff never reads binary into string
	if err := os.WriteFile(filepath.Join(wsDir, "untracked_tool.exe"), bigExe[:512*1024], 0644); err != nil {
		t.Fatal(err)
	}
	ide.ws.InvalidateGitStatusCache()

	// 4. Verify /api/git/log succeeds despite broken remote ref and skips unpacking 2.5MB binary
	logRes := doJSONReq(t, ide, http.MethodGet, "/api/git/log?ref=--all&limit=50", nil)
	if len(logRes["commits"].([]any)) == 0 {
		t.Fatalf("expected /api/git/log to return commits despite broken remote ref")
	}

	// 5. Verify /api/git/show?summary=1 returns metadata + file list WITHOUT dumping multi-file patches
	showSummary := doJSONReq(t, ide, http.MethodGet, "/api/git/show?hash="+url.QueryEscape(heavyHash)+"&summary=1", nil)
	if showSummary["summaryOnly"] != true {
		t.Fatalf("expected summaryOnly=true on /api/git/show?summary=1, got %+v", showSummary["summaryOnly"])
	}
	summaryFiles := showSummary["files"].([]any)
	if len(summaryFiles) < 25 {
		t.Fatalf("expected >= 25 files in heavy commit summary, got %d", len(summaryFiles))
	}
	foundBinaryExe := false
	for _, rawF := range summaryFiles {
		fm := rawF.(map[string]any)
		if patch, _ := fm["patch"].(string); patch != "" {
			t.Fatalf("expected summary=1 NOT to include inline file patches, found patch of len %d on %v", len(patch), fm["path"])
		}
		if fm["path"] == "app_binary.exe" && fm["binary"] == true {
			foundBinaryExe = true
		}
	}
	if !foundBinaryExe {
		t.Fatalf("expected app_binary.exe marked binary=true in commit summary")
	}

	// 6. Verify on-demand single-file diff (/api/git/commit-diff) short-circuits binaries & caps huge 2,400-line diffs!
	binDiff := doJSONReq(t, ide, http.MethodGet, "/api/git/commit-diff?hash="+url.QueryEscape(heavyHash)+"&path=app_binary.exe", nil)
	if binDiff["binary"] != true || binDiff["diff"] != "" {
		t.Fatalf("expected /api/git/commit-diff on .exe to short-circuit with binary=true and empty diff, got %+v", binDiff)
	}

	hugeDiff := doJSONReq(t, ide, http.MethodGet, "/api/git/commit-diff?hash="+url.QueryEscape(heavyHash)+"&path=src/huge_generated.gleam", nil)
	if hugeDiff["truncated"] != true {
		t.Fatalf("expected 2,400-line diff to be safely capped with truncated=true")
	}
	hugeDiffLines := strings.Count(hugeDiff["diff"].(string), "\n")
	if hugeDiffLines > 1010 {
		t.Fatalf("expected capped diff <= 1010 lines, got %d lines", hugeDiffLines)
	}

	// 7. Verify working-tree untracked .exe diff short-circuits as binary
	untrackedExeDiff := doJSONReq(t, ide, http.MethodGet, "/api/git/diff?path=untracked_tool.exe&staged=false", nil)
	if untrackedExeDiff["binary"] != true {
		t.Fatalf("expected working-tree diff on untracked .exe to report binary=true, got %+v", untrackedExeDiff)
	}

	// 8. Verify historical file-at rejects binary .exe with HTTP 400 instead of dumping 2.5 MB binary
	binSnapReq := httptest.NewRequest(http.MethodGet, "/api/git/file-at?hash="+url.QueryEscape(heavyHash)+"&path=app_binary.exe", nil)
	binSnapRec := httptest.NewRecorder()
	ide.ServeHTTP(binSnapRec, binSnapReq)
	if binSnapRec.Code != http.StatusBadRequest {
		t.Fatalf("expected HTTP 400 rejecting binary /api/git/file-at, got %d", binSnapRec.Code)
	}

	// 9. Hammer 24 concurrent Git API requests to verify bounded semaphore stability (zero deadlock / zero crash)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			var path string
			switch idx % 4 {
			case 0:
				path = "/api/git/status"
			case 1:
				path = "/api/git/log?ref=--all&limit=30"
			case 2:
				path = "/api/git/show?hash=" + url.QueryEscape(heavyHash) + "&summary=1"
			case 3:
				path = fmt.Sprintf("/api/git/commit-diff?hash=%s&path=src/batch_mod_%02d.gleam", url.QueryEscape(heavyHash), idx%24)
			}
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			ide.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("concurrent request %s failed with HTTP %d: %s", path, rec.Code, rec.Body.String())
			}
		}(i)
	}
	wg.Wait()
}

func TestJavaScriptAndErlangSyntaxLintFormatAndRun(t *testing.T) {
	wsDir := t.TempDir()
	ide, err := NewIDEServer(wsDir)
	if err != nil {
		t.Fatal(err)
	}

	hasDiagCode := func(diags []any, code string) (map[string]any, bool) {
		for _, raw := range diags {
			dm := raw.(map[string]any)
			if dm["code"] == code {
				return dm, true
			}
		}
		return nil, false
	}

	// 1. Valid JavaScript FFI module (`src/platform_ffi.mjs`) + Gleam @external cross-reference
	jsOk := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path": "src/platform_ffi.mjs",
	})
	if jsOk["language"] != "javascript" || jsOk["validSyntax"] != true {
		t.Fatalf("expected src/platform_ffi.mjs to pass JS syntax analysis, got: %+v", jsOk)
	}
	jsFFI, _ := jsOk["ffiLinks"].([]any)
	if len(jsFFI) == 0 {
		t.Fatalf("expected Gleam @external(javascript, ...) FFI cross-link on src/platform_ffi.mjs, got 0")
	}

	// 2. JavaScript Lint Rules + Quick Fixes + Missing Gleam FFI Export detection
	jsLintRes := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path": "src/platform_ffi.mjs",
		"content": `export function helper_calc(x) {
  var count = x;
  debugger;
  if (count == 0) {
    try {
      return 1;
    } catch (e) {}
  }
  return count;
}
`,
	})
	jsLintDiags := jsLintRes["diagnostics"].([]any)
	for _, expectedCode := range []string{"JS_NO_VAR", "JS_NO_DEBUGGER", "JS_EQEQEQ", "JS_EMPTY_CATCH", "JS_FFI_MISSING_EXPORT"} {
		dm, ok := hasDiagCode(jsLintDiags, expectedCode)
		if !ok {
			t.Fatalf("expected JS diagnostic %s, got: %+v", expectedCode, jsLintDiags)
		}
		if expectedCode == "JS_NO_VAR" || expectedCode == "JS_EQEQEQ" || expectedCode == "JS_FFI_MISSING_EXPORT" {
			qfs, _ := dm["quickFixes"].([]any)
			if len(qfs) == 0 {
				t.Fatalf("expected quickFixes on %s, got none", expectedCode)
			}
		}
	}

	// 3. JavaScript Syntax Error detection
	jsBroken := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path":    "src/broken_syntax.mjs",
		"content": "export function broken(a, b) {\n  const total = (a + b;\n  return total;\n}\n",
	})
	if jsBroken["validSyntax"] != false {
		t.Fatalf("expected broken JS to have validSyntax=false, got: %+v", jsBroken)
	}

	// 4. Valid Erlang FFI module (`src/platform_ffi.erl`) + fun Name/Arity syntax + Gleam @external cross-reference
	erlValidSrc := `-module(platform_ffi).
-export([target_name/0, runtime_info/0, map_items/1]).

target_name() ->
    <<"BEAM (Erlang/OTP)"/utf8>>.

runtime_info() ->
    <<"BEAM OTP Ready"/utf8>>.

double_item(X) ->
    X * 2.

map_items(List) ->
    lists:map(fun double_item/1, List).
`
	erlOk := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path":    "src/platform_ffi.erl",
		"content": erlValidSrc,
	})
	if erlOk["language"] != "erlang" || erlOk["validSyntax"] != true {
		t.Fatalf("expected valid Erlang with fun double_item/1 to have validSyntax=true, got: %+v", erlOk)
	}
	if len(erlOk["diagnostics"].([]any)) != 0 {
		t.Fatalf("expected 0 diagnostics on clean Erlang module, got: %+v", erlOk["diagnostics"])
	}
	erlFFI, _ := erlOk["ffiLinks"].([]any)
	if len(erlFFI) == 0 {
		t.Fatalf("expected Gleam @external(erlang, ...) FFI cross-link on src/platform_ffi.erl, got 0")
	}

	// 5. Erlang Lint Rules (`ERL_MODULE_MISMATCH`, `ERL_UNDEFINED_EXPORT`, `ERL_UNUSED_VAR`, `ERL_UNUSED_FUNCTION`, `ERL_FFI_MISSING_EXPORT`)
	erlLintRes := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path": "src/platform_ffi.erl",
		"content": `-module(wrong_module_name).
-export([ghost_fn/1, compute/1]).

compute(Input) ->
    UnusedTemp = Input + 10,
    {ok, Input}.

orphan_helper() ->
    ok.
`,
	})
	erlLintDiags := erlLintRes["diagnostics"].([]any)
	for _, expectedCode := range []string{
		"ERL_MODULE_MISMATCH",
		"ERL_UNDEFINED_EXPORT",
		"ERL_UNUSED_VAR",
		"ERL_UNUSED_FUNCTION",
		"ERL_FFI_MISSING_EXPORT",
	} {
		if _, ok := hasDiagCode(erlLintDiags, expectedCode); !ok {
			t.Fatalf("expected Erlang diagnostic %s, got: %+v", expectedCode, erlLintDiags)
		}
	}

	// 6. Erlang Block Delimiter Error (`case ... of` missing `end`)
	erlBroken := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
		"path": "src/broken_actor.erl",
		"content": `-module(broken_actor).
-export([handle/1]).

handle(Msg) ->
    case Msg of
        ping -> pong.
`,
	})
	if erlBroken["validSyntax"] != false {
		t.Fatalf("expected unclosed Erlang case block to report validSyntax=false, got: %+v", erlBroken)
	}

	// 7. Code Formatting (`/api/intel/format`) for JavaScript and Erlang
	jsFmt := doJSONReq(t, ide, http.MethodPost, "/api/intel/format", map[string]any{
		"path":    "src/messy.mjs",
		"content": "export function calc(x) {\nif (x > 0) {\nreturn x * 2;\n}\nreturn 0;\n}\n",
		"save":    false,
	})
	if !strings.Contains(jsFmt["formatted"].(string), "  if (x > 0) {\n    return x * 2;\n  }") {
		t.Fatalf("unexpected formatted JS output:\n%s", jsFmt["formatted"].(string))
	}

	erlFmt := doJSONReq(t, ide, http.MethodPost, "/api/intel/format", map[string]any{
		"path":    "src/messy_actor.erl",
		"content": "-module(messy_actor).\n-export([loop/1]).\n\nloop(State) ->\ncase State of\nready ->\nok;\n_ ->\nerror\nend.\n",
		"save":    false,
	})
	if !strings.Contains(erlFmt["formatted"].(string), "    case State of\n        ready ->") {
		t.Fatalf("unexpected formatted Erlang output:\n%s", erlFmt["formatted"].(string))
	}

	// 8. Standalone Execution (`/api/run`) for `.erl` and `.mjs`
	runErl := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
		"filePath": "src/platform_ffi.erl",
	})
	if runErl["success"] != true || !strings.Contains(runErl["stdout"].(string), "target_name") {
		t.Fatalf("expected standalone .erl execution on src/platform_ffi.erl to succeed, got: %+v", runErl)
	}

	if _, lookErr := exec.LookPath("node"); lookErr == nil {
		runJSFFI := doJSONReq(t, ide, http.MethodPost, "/api/run", map[string]any{
			"filePath": "src/platform_ffi.mjs",
		})
		if runJSFFI["success"] != true || !strings.Contains(runJSFFI["stdout"].(string), "target_name") {
			t.Fatalf("expected standalone .mjs execution on exported 0-arg FFI module to succeed, got: %+v", runJSFFI)
		}
	}

	// 9. Embedded CSS & JS Verification for Highlighters & Visual Structure/Lint Map
	fetchAsset := func(p string) string {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		ide.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: HTTP %d", p, rec.Code)
		}
		return rec.Body.String()
	}
	css := fetchAsset("/styles.css")
	for _, sel := range []string{".tok-var", ".tok-atom", ".tok-macro", ".tok-mod", ".tok-regex", ".tok-interp", ".lang-map-scroll", ".lang-js-banner", ".lang-erl-banner"} {
		if !strings.Contains(css, sel) {
			t.Fatalf("expected embedded styles.css to contain %s", sel)
		}
	}
	js := fetchAsset("/app.js")
	for _, fn := range []string{"function highlightErlangLine(", "function highlightJSLine(", "function renderLangStructureMapPane(", "function runLangAnalyzeNow(", "ERLANG_COMPLETION_CATALOG", "JS_COMPLETION_CATALOG"} {
		if !strings.Contains(js, fn) {
			t.Fatalf("expected embedded app.js to contain %s", fn)
		}
	}
}

func TestVSCodeFindAndReplaceWidgetEmbeddedUI(t *testing.T) {
	ide, err := NewIDEServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	fetchAsset := func(p string) string {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		ide.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: HTTP %d", p, rec.Code)
		}
		return rec.Body.String()
	}

	html := fetchAsset("/")
	for _, id := range []string{
		`id="primaryFindOverlay"`,
		`id="secondaryFindOverlay"`,
		`id="findWidgetResizeHandle"`,
		`id="btnToggleFindReplace"`,
		`id="btnFindMatchCase"`,
		`id="btnFindWholeWord"`,
		`id="btnFindRegex"`,
		`id="btnFindInSelection"`,
		`id="btnReplacePreserveCase"`,
		`id="findReplaceRow"`,
		`id="findRegexError"`,
	} {
		if !strings.Contains(html, id) {
			t.Fatalf("expected embedded index.html to contain VS Code Find widget element %s", id)
		}
	}

	css := fetchAsset("/styles.css")
	for _, sel := range []string{
		`.find-overlay-content`,
		`mark.find-mark`,
		`mark.find-mark.current`,
		`.find-input-shell`,
		`.find-opt-btn`,
		`.find-resize-sash`,
		`.find-regex-error`,
	} {
		if !strings.Contains(css, sel) {
			t.Fatalf("expected embedded styles.css to contain VS Code Find selector %s", sel)
		}
	}

	js := fetchAsset("/app.js")
	for _, token := range []string{
		`function recomputeFindMatches(`,
		`function renderFindMatchOverlay(`,
		`function revealFindMatchInViewport(`,
		`function stepFindMatch(`,
		`function replaceCurrentFindMatch(`,
		`function replaceAllFindMatches(`,
		`function toggleFindOption(`,
		`function closeFindWidget(`,
		`compositionstart`,
		`compositionend`,
	} {
		if !strings.Contains(js, token) {
			t.Fatalf("expected embedded app.js to contain VS Code Find engine token %s", token)
		}
	}
	if strings.Contains(js, "function findInEditor(") {
		t.Fatalf("legacy focus-stealing findInEditor must not remain in app.js")
	}

	// Regression guard: recomputeFindMatches runs on every editor keystroke while Find is open
	// and MUST NEVER call setSelectionRange (which would hijack the user's typing caret onto a search match!).
	recomputeIdx := strings.Index(js, "function recomputeFindMatches(")
	overlayIdx := strings.Index(js, "function renderFindMatchOverlay(")
	if recomputeIdx < 0 || overlayIdx <= recomputeIdx {
		t.Fatalf("failed locating recomputeFindMatches body in app.js")
	}
	recomputeBody := js[recomputeIdx:overlayIdx]
	if strings.Contains(recomputeBody, ".setSelectionRange(") {
		t.Fatalf("recomputeFindMatches must NEVER call setSelectionRange (causes typing after Find to jump to search matches)")
	}
	if !strings.Contains(js, "pendingEditorSelection") {
		t.Fatalf("expected VS Code pendingEditorSelection handoff in app.js")
	}
}

func TestEditorFocusRetentionAndZeroIOLiveTypingSpeed(t *testing.T) {
	ide, err := NewIDEServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// 1. Verify Win32 WM_SETFOCUS handler preserves WebView2 DOM focus instead of calling MoveFocus(0)
	desktopSrcBytes, err := os.ReadFile(filepath.Join("..", "..", "cmd", "gleam-ide", "desktop_windows.go"))
	if err != nil {
		t.Fatalf("failed reading desktop_windows.go: %v", err)
	}
	desktopSrc := string(desktopSrcBytes)
	if strings.Contains(desktopSrc, "MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)") {
		t.Fatalf("desktop_windows.go must not call MoveFocus(PROGRAMMATIC) on WM_SETFOCUS (resets active DOM element on IME/focus transitions)")
	}
	for _, must := range []string{"procGetFocus", "procIsChild", "procSetFocus", "procGetWindow"} {
		if !strings.Contains(desktopSrc, must) {
			t.Fatalf("expected desktop_windows.go to use %s to preserve WebView2 focus", must)
		}
	}

	// 2. Verify frontend O(1) incremental DOM patcher, IME guards, and runtime error removal
	req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	rec := httptest.NewRecorder()
	ide.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /app.js failed: %d", rec.Code)
	}
	appJS := rec.Body.String()
	for _, tok := range []string{
		"function patchCodeLayerIncremental(",
		"function patchGutterLayerIncremental(",
		"editorComposing",
		"secEditorComposing",
		"e.keyCode === 229",
		"fastLive: Boolean(fastLive)",
	} {
		if !strings.Contains(appJS, tok) {
			t.Fatalf("expected app.js to contain %s", tok)
		}
	}
	if strings.Contains(appJS, "renderOutline();") {
		t.Fatalf("undefined renderOutline() call must not remain in app.js")
	}

	// 3. Benchmark 30 rapid Gleam live-typing analyses + 30 rapid JS/Erlang fastLive analyses
	// Warm initial cache once (simulating initial file open)
	_ = doJSONReq(t, ide, http.MethodPost, "/api/intel/analyze", map[string]any{
		"activeFile":     "src/gleam_showcase.gleam",
		"target":         "erlang",
		"includePreview": false,
	})

	start := time.Now()
	for i := 0; i < 30; i++ {
		src := fmt.Sprintf("import gleam/io\n\npub fn main() {\n  let x = %d\n  io.println(\"step\")\n}\n", i)
		res := doJSONReq(t, ide, http.MethodPost, "/api/intel/analyze", map[string]any{
			"activeFile":     "src/gleam_showcase.gleam",
			"target":         "erlang",
			"includePreview": false,
			"unsaved": map[string]string{
				"src/gleam_showcase.gleam": src,
			},
		})
		if res["target"] != "erlang" {
			t.Fatalf("unexpected analyze target: %+v", res["target"])
		}
	}
	for i := 0; i < 30; i++ {
		jsSrc := fmt.Sprintf("export function target_name() {\n  const step = %d;\n  return \"js-\" + step;\n}\nexport function runtime_info() {\n  return \"Node\";\n}\n", i)
		res := doJSONReq(t, ide, http.MethodPost, "/api/lang/analyze", map[string]any{
			"path":     "src/platform_ffi.mjs",
			"content":  jsSrc,
			"fastLive": true,
		})
		if res["validSyntax"] != true {
			t.Fatalf("expected fastLive JS analyze validSyntax=true, got %+v", res)
		}
	}
	elapsed := time.Since(start)
	t.Logf("60 rapid live-typing analyses (30 Gleam + 30 JS fastLive) completed in %v (avg %v/keystroke)", elapsed, elapsed/60)
	if elapsed > 1200*time.Millisecond {
		t.Fatalf("expected 60 live-typing analyses to complete in < 1.2s without disk walks or child spawns, took %v", elapsed)
	}

	// 4. Verify writing a new file on disk immediately invalidates the in-memory source cache
	doJSONReq(t, ide, http.MethodPost, "/api/files/write", map[string]any{
		"path":    "src/newly_added.gleam",
		"content": "pub fn fresh_helper() -> Int {\n  777\n}\n",
	})
	afterWrite := doJSONReq(t, ide, http.MethodPost, "/api/intel/analyze", map[string]any{
		"activeFile":     "src/caller_mod.gleam",
		"target":         "erlang",
		"includePreview": false,
		"unsaved": map[string]string{
			"src/caller_mod.gleam": "import newly_added\n\npub fn check() -> Int {\n  newly_added.fresh_helper()\n}\n",
		},
	})
	for _, rawD := range afterWrite["diagnostics"].([]any) {
		dm := rawD.(map[string]any)
		if dm["file"] == "src/caller_mod.gleam" && dm["severity"] == "error" {
			t.Fatalf("expected newly_added module to be immediately visible after /api/files/write cache invalidation, got error: %+v", dm)
		}
	}
}
