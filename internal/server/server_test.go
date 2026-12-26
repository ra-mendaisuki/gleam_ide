package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
