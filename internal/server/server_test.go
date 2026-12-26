package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
