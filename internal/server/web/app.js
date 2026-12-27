/* ============================================================================
   Gleam Studio IDE — Frontend Controller & High-Precision Code Editor Engine
   ============================================================================ */

(() => {
  "use strict";

  const state = {
    workspaceDir: "",
    ideBaseDir: "",
    siblingDirs: [],
    isNativeDesktop: false,
    config: { name: "gleam_showcase", target: "erlang", jsRuntime: "nodejs", typescriptDeclarations: true, dependencies: {}, devDependencies: {} },
    toolchain: {},
    settings: { theme: "vscode-dark", fontSize: 14, formatOnSave: true, autoSave: false, minimap: true, wordWrap: false, includeBuild: false, customPaths: {} },
    recentWorkspaces: (() => {
      try {
        const arr = JSON.parse(localStorage.getItem("gleam_ide_recent_ws") || "[]");
        return Array.isArray(arr) ? arr : [];
      } catch (_) {
        return [];
      }
    })(),
    recentFiles: (() => {
      try {
        const arr = JSON.parse(localStorage.getItem("gleam_ide_recent_files") || "[]");
        return Array.isArray(arr) ? arr : [];
      } catch (_) {
        return [];
      }
    })(),
    navHistory: [],
    navIndex: -1,
    suppressNavRecord: false,
    zenMode: false,
    prevZenState: null,
    showActionToolbar: localStorage.getItem("gleam_ide_action_tb") !== "0",
    showStatusBar: localStorage.getItem("gleam_ide_statusbar") !== "0",
    activeTopMenuId: null,
    tree: null,
    collapsedDirs: new Set(),
    tabs: [], // { kind, path, fileKind, fileMeta, content, savedContent, scrollTop, selectionStart, csvMode, hexOffset, hexBytes, hexPatches, forceHex }
    activePath: "",
    diagnostics: [],
    clientDiagnostics: {}, // path -> Diagnostic[] (live JSON syntax diagnostics, etc.)
    outline: [],
    symbolsByModule: {},
    targetSummary: null,
    preview: null,
    peekOtherTarget: false,
    beamProcesses: [],
    lastExecution: null,
    tests: [],
    lastTestComparison: null,
    git: { available: false, isRepo: false, branch: "main", changes: [], recentCommits: [], remotes: [], branchDetails: [], remoteBranches: [], stashes: [], tags: [], repo: {} },
    gitSubtab: "history", // "history" | "branches" | "remotes" | "repo"
    gitLogRef: "--all",
    gitLogSearch: "",
    gitLogCommits: null,
    gitSelectedHash: "", // commit hash or "__working__"
    gitCommitDetail: null,
    gitDiffMode: "split", // "split" (Before/After) | "unified"
    gitLayout: localStorage.getItem("gleam_ide_git_layout") || "vertical", // "vertical" (Top Graph / Bottom Diff) | "horizontal"
    gitPaneZoom: "split", // "split" | "graph_max" | "diff_max"
    gitWorkspaceMaximized: false,
    gitPrevShellState: null,
    gitGraphHeightPct: parseFloat(localStorage.getItem("gleam_ide_git_graph_h") || "42") || 42,
    gitGraphWidthPx: parseInt(localStorage.getItem("gleam_ide_git_graph_w") || "450", 10) || 450,
    gitFilesPaneWidth: parseInt(localStorage.getItem("gleam_ide_git_files_w") || "305", 10) || 305,
    gitFilesPaneCollapsed: localStorage.getItem("gleam_ide_git_files_collapsed") === "1",
    gitMetaHeightPx: parseInt(localStorage.getItem("gleam_ide_git_meta_h") || "195", 10) || 195,
    gitMetaCollapsed: false,
    gitDiffBeforePct: parseFloat(localStorage.getItem("gleam_ide_git_diff_split") || "50") || 50,
    gitColWidths: (() => {
      try {
        const raw = JSON.parse(localStorage.getItem("gleam_ide_git_cols") || "null");
        if (raw && typeof raw === "object") return raw;
      } catch (_) {}
      return { graph: 96, desc: 430, stat: 125, author: 145, date: 185, hash: 96 };
    })(),
    gitSideTopOpen: localStorage.getItem("gleam_ide_git_side_top") !== "0",
    gitSideChangesHeightPx: parseInt(localStorage.getItem("gleam_ide_git_side_ch_h") || "165", 10) || 165,
    gitSingleFileDiff: true,
    gitFilterFile: "",
    gitDiffMaxRows: 320,
    gitActiveFilePatch: "",
    gitActiveFileTruncated: false,
    gitActiveFileLoading: false,
    gitGraphScrollTop: 0,
    gitSideScrollTop: 0,
    gitSideSecChangesOpen: true,
    gitSideSecGraphOpen: true,
    gitSideExpandedHash: "",
    gitSideExpandedFiles: null,
    gitLastOpLog: "",
    gitBusy: false,
    pkgCatalog: [],
    pkgFilter: "all",
    pkgSyncing: false,
    syncedPackages: [],
    activePkgSubtab: "details", // "details" | "modules" | "examples" | "changelog"
    breakpoints: {}, // path -> Set<line>
    debugSession: null, // DebugState when active
    watches: [],
    splitOpen: false,
    splitOrientation: localStorage.getItem("gleam_ide_split_orient") === "vertical" ? "vertical" : "horizontal", // "horizontal" (Left/Right) | "vertical" (Top/Bottom)
    splitRatio: (() => {
      const r = parseFloat(localStorage.getItem("gleam_ide_split_ratio") || "0.5");
      return Number.isFinite(r) && r >= 0.15 && r <= 0.85 ? r : 0.5;
    })(),
    maximizedGroup: "", // "" | "left" | "right"
    editorAreaMaximized: false,
    prevMaxEditorState: null,
    syncSplitScroll: false,
    focusedEditorGroup: "left", // "left" | "right"
    rightTabs: [], // tabs open in the Right / Bottom Editor Group
    closedTabsHistory: [], // stack of { path, kind, pkgName, group } for Ctrl+Shift+T
    dragTabPayload: null, // { source: "left"|"right"|"tree", path }
    secondaryMode: "file", // "file" | "diff" | "json_tree"
    secondaryPath: "",
    secondaryDiffTitle: "",
    secondaryDiffText: "",
    acItems: [],
    acIndex: 0,
    acPrefixLen: 0,
    paletteMode: "commands", // "commands" | "files" | "symbols"
    paletteItems: [],
    paletteIndex: 0,
    termCmdHistory: [],
    termHistIdx: -1,
    replCmdHistory: [],
    replHistIdx: -1,
    wsCaseSensitive: false,
    wsRegex: false,
  };

  // DOM Shortcuts
  const $ = (id) => document.getElementById(id);
  const textarea = $("primaryTextarea");
  const highlightPre = $("primaryHighlight");
  const findOverlay = $("primaryFindOverlay");
  const highlightContent = $("primaryHighlightContent");
  const gutterEl = $("primaryGutter");
  const gutterContent = $("primaryGutterContent");
  const minimap = $("minimapCanvas");
  const secTextarea = $("secondaryTextarea");
  const secFindOverlay = $("secondaryFindOverlay");
  const secHighlightContent = $("secondaryHighlightContent");
  const secGutterEl = $("secondaryGutter");
  const secGutterContent = $("secondaryGutterContent");
  const secMinimap = $("secondaryMinimapCanvas");

  const findState = {
    open: false,
    replaceOpen: false,
    group: "left", // "left" | "right"
    matchCase: false,
    wholeWord: false,
    useRegex: false,
    inSelection: false,
    preserveCase: false,
    selectionRange: null, // { startOffset, endOffset, startLine, endLine }
    anchorOffset: 0,
    pendingEditorSelection: null, // { start, end } set only when navigating from Find UI; cleared as soon as user clicks/types in editor
    matches: [], // Array<{ start, end, line, col, text, captures }>
    activeIndex: -1,
    regexError: "",
    history: [],
    historyIdx: -1,
    replaceHistory: [],
    replaceHistoryIdx: -1,
    inputWidthPx: Math.max(150, Math.min(540, parseInt(localStorage.getItem("gleam_ide_find_w") || "232", 10) || 232)),
    isComposing: false,
  };

  let analyzeTimer = null;
  let analyzeAbort = null;
  let langAnalyzeTimer = null;
  let langAnalyzeFullTimer = null;
  let langAnalyzeAbort = null;
  let acTimer = null;
  let acAbort = null;
  let hoverTimer = null;
  let hoverAbort = null;
  let autoSaveTimer = null;
  let jsonValidateTimer = null;
  let csvBarTimer = null;
  let minimapRepaintTimer = null;
  let secMinimapRepaintTimer = null;
  let winTitleTimer = null;
  let lastSyncedWindowTitle = "";
  let lastCompiledCodeKey = "";
  let lastDtsCodeKey = "";
  let editorComposing = false;
  let secEditorComposing = false;
  let lastFocusedInputEl = null;
  let scrollRafPending = false;
  let secScrollRafPending = false;
  let syncScrollLock = false;
  let lastRenderedCurLine = -1;
  let lastRenderedPath = "";
  const primaryLayerCache = { path: "", ext: "", wordWrap: false, lines: [], classes: [], gutterStates: [] };
  const secondaryLayerCache = { path: "", ext: "", wordWrap: false, lines: [], classes: [], gutterStates: [] };
  let cachedMinimap = { lines: [""], fileDiags: new Map(), bpSet: new Set() };
  const minimapOffscreen = document.createElement("canvas");
  let minimapStaticDirty = true;
  let cachedSecMinimap = { lines: [""], fileDiags: new Map(), bpSet: new Set() };
  const secMinimapOffscreen = document.createElement("canvas");
  let secMinimapStaticDirty = true;
  const gitCommitDetailCache = new Map(); // fullHash -> GitCommitDetail (summary metadata + file list, max 40)
  const gitSingleFileDiffCache = new Map(); // "hash\0path" -> { diff, binary, truncated } (max 36)
  let lastGitDetailCacheVersion = "";
  let lastRenderedInspectorKey = "";
  let gitShowAbort = null;
  let gitFileDiffAbort = null;

  function isNonTextBinaryPath(relPath) {
    const clean = (relPath || "").replace(/\s*\(ステージ済み\)$/, "").toLowerCase().trim();
    return /\.(exe|exe~|dll|dll~|syso|sys|obj|o|a|so|dylib|bin|wasm|beam|pdf|png|jpg|jpeg|gif|webp|ico|bmp|zip|tar|gz|7z|rar|woff|woff2|ttf|otf|mp3|mp4|wav|avi|mov|pdb|dmp|pack|idx)$/.test(clean);
  }

  function isJavaScriptFilePath(relPath) {
    const lower = (relPath || "").toLowerCase().trim();
    return /\.(js|mjs|cjs|jsx|ts|tsx)$/.test(lower);
  }

  function isErlangFilePath(relPath) {
    const lower = (relPath || "").toLowerCase().trim();
    return /\.(erl|hrl|app)$/.test(lower) || lower.endsWith(".app.src");
  }

  function isJSErlangFilePath(relPath) {
    return isJavaScriptFilePath(relPath) || isErlangFilePath(relPath);
  }

  function commentPrefixForPath(relPath) {
    if (isErlangFilePath(relPath)) return "%";
    const lower = (relPath || "").toLowerCase();
    if (lower.endsWith(".toml")) return "#";
    return "//";
  }

  function syncGitDetailCacheVersion(g = state.git) {
    const ver = [
      state.workspaceDir || "",
      g?.repo?.headFullHash || "",
      (g?.branches || []).join(","),
      (g?.remoteBranches || []).map((r) => `${r.name}:${r.lastHash || ""}`).join(","),
      (g?.tags || []).map((t) => `${t.name}:${t.hash || ""}`).join(","),
    ].join("|");
    if (ver !== lastGitDetailCacheVersion) {
      gitCommitDetailCache.clear();
      gitSingleFileDiffCache.clear();
      lastGitDetailCacheVersion = ver;
    }
  }

  function setBoundedMapEntry(map, key, val, maxEntries) {
    if (map.has(key)) map.delete(key);
    map.set(key, val);
    while (map.size > maxEntries) {
      const oldest = map.keys().next().value;
      map.delete(oldest);
    }
  }

  async function fetchGitCommitDetailCached(targetHash, signal) {
    if (!targetHash || targetHash === "__working__") return null;
    syncGitDetailCacheVersion(state.git);
    if (gitCommitDetailCache.has(targetHash)) {
      return gitCommitDetailCache.get(targetHash);
    }
    // summary=1 fetches commit metadata + file stats in ONE single git.exe process without dumping multi-file patches!
    const detail = await api(`/api/git/show?hash=${encodeURIComponent(targetHash)}&summary=1`, signal ? { signal } : {});
    if (detail) {
      if (detail.fullHash) setBoundedMapEntry(gitCommitDetailCache, detail.fullHash, detail, 40);
      setBoundedMapEntry(gitCommitDetailCache, targetHash, detail, 40);
    }
    return detail;
  }

  async function fetchGitSingleFileDiffCached(detail, fileEntry, signal) {
    if (!detail || !fileEntry) return { diff: "", binary: false, truncated: false };
    const realPath = fileEntry.rawPath || fileEntry.path || "";
    if (fileEntry.binary || isNonTextBinaryPath(realPath)) {
      return { diff: "", binary: true, truncated: false };
    }
    if (typeof fileEntry.patch === "string" && fileEntry.patch.length > 0) {
      return { diff: fileEntry.patch, binary: Boolean(fileEntry.binary), truncated: Boolean(fileEntry.truncated) };
    }
    if (detail.isWorkingTree) {
      const d = await api(
        `/api/git/diff?path=${encodeURIComponent(realPath)}&staged=${Boolean(fileEntry.staged)}`,
        signal ? { signal } : {}
      );
      return {
        diff: d.diff || "",
        binary: Boolean(d.binary) || (d.diff || "").includes("Binary files "),
        truncated: Boolean(d.truncated),
      };
    }
    const commitHash = detail.fullHash || detail.hash;
    const cacheKey = `${commitHash}\x00${realPath}`;
    if (gitSingleFileDiffCache.has(cacheKey)) {
      return gitSingleFileDiffCache.get(cacheKey);
    }
    const res = await api(
      `/api/git/commit-diff?hash=${encodeURIComponent(commitHash)}&path=${encodeURIComponent(realPath)}`,
      signal ? { signal } : {}
    );
    const entry = {
      diff: res.diff || "",
      binary: Boolean(res.binary),
      truncated: Boolean(res.truncated),
    };
    setBoundedMapEntry(gitSingleFileDiffCache, cacheKey, entry, 36);
    return entry;
  }

  function pickDefaultCommitFile(detail, preferredFilter = "") {
    const files = detail?.files || [];
    if (files.length === 0) return null;
    if (preferredFilter) {
      const found = files.find((f) => f.path === preferredFilter || (f.rawPath && f.rawPath === preferredFilter));
      if (found) return found;
    }
    const firstText = files.find((f) => !f.binary && !isNonTextBinaryPath(f.rawPath || f.path));
    return firstText || files[0];
  }

  async function selectAndLoadSingleCommitFileDiff(detail, preferredFilter = "", rerenderFn = null) {
    if (gitFileDiffAbort) gitFileDiffAbort.abort();
    const picked = pickDefaultCommitFile(detail, preferredFilter);
    if (!picked) {
      state.gitFilterFile = "";
      state.gitActiveFilePatch = "";
      state.gitActiveFileTruncated = false;
      state.gitActiveFileLoading = false;
      if (rerenderFn) rerenderFn();
      return;
    }
    state.gitFilterFile = picked.path;
    state.gitDiffMaxRows = 320;
    const realPath = picked.rawPath || picked.path;
    if (picked.binary || isNonTextBinaryPath(realPath)) {
      picked.binary = true;
      state.gitActiveFilePatch = "";
      state.gitActiveFileTruncated = false;
      state.gitActiveFileLoading = false;
      if (rerenderFn) rerenderFn();
      return;
    }

    const commitHash = detail.fullHash || detail.hash;
    const cacheKey = `${commitHash}\x00${realPath}`;
    if (!detail.isWorkingTree && gitSingleFileDiffCache.has(cacheKey)) {
      const hit = gitSingleFileDiffCache.get(cacheKey);
      state.gitActiveFilePatch = hit.diff;
      state.gitActiveFileTruncated = hit.truncated;
      picked.binary = hit.binary;
      state.gitActiveFileLoading = false;
      if (rerenderFn) rerenderFn();
      return;
    }

    state.gitActiveFileLoading = true;
    state.gitActiveFilePatch = "";
    state.gitActiveFileTruncated = false;
    if (rerenderFn) rerenderFn();

    gitFileDiffAbort = new AbortController();
    const sig = gitFileDiffAbort.signal;
    const expectedCommit = detail.isWorkingTree ? "__working__" : commitHash;
    const expectedFile = picked.path;
    try {
      const loaded = await fetchGitSingleFileDiffCached(detail, picked, sig);
      if (sig.aborted) return;
      if (state.gitSelectedHash !== expectedCommit && (state.gitCommitDetail?.fullHash || state.gitCommitDetail?.hash) !== expectedCommit) {
        return;
      }
      if (state.gitFilterFile !== expectedFile) return;
      picked.binary = loaded.binary;
      state.gitActiveFilePatch = loaded.diff;
      state.gitActiveFileTruncated = loaded.truncated;
      state.gitActiveFileLoading = false;
      if (rerenderFn) rerenderFn();
    } catch (err) {
      if (err && err.name === "AbortError") return;
      state.gitActiveFileLoading = false;
      state.gitActiveFilePatch = "";
      if (rerenderFn) rerenderFn();
    }
  }

  // ==================== API CLIENT ====================
  async function api(url, opts = {}) {
    const fetchOpts = { method: opts.method || "GET", headers: {} };
    if (opts.signal) fetchOpts.signal = opts.signal;
    if (opts.body !== undefined) {
      fetchOpts.method = opts.method || "POST";
      fetchOpts.headers["Content-Type"] = "application/json";
      fetchOpts.body = JSON.stringify(opts.body);
    }
    const res = await fetch(url, fetchOpts);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    return data;
  }

  function toast(msg) {
    const el = document.createElement("div");
    el.className = "toast";
    el.textContent = msg;
    $("toastContainer").appendChild(el);
    setTimeout(() => el.remove(), 3200);
  }

  function isTabUsingCodeEditor(tab) {
    if (!tab || tab.kind === "package" || tab.kind === "git") return false;
    if (tab.forceHex) return false;
    const fk = tab.fileKind || "text";
    if (fk === "pdf" || fk === "image" || fk === "binary") return false;
    if (fk === "csv" && tab.csvMode !== "raw") return false;
    return true;
  }

  function isTabDirty(tab) {
    if (!tab || tab.kind === "package" || tab.kind === "git") return false;
    if (tab.fileKind === "binary" || tab.forceHex) {
      return Boolean(tab.hexPatches && tab.hexPatches.size > 0);
    }
    if (tab.fileKind === "pdf" || tab.fileKind === "image") return false;
    if (tab.fileMeta?.truncated) return false;
    return tab.content !== tab.savedContent;
  }

  function getAllDiagnostics() {
    const out = [...(state.diagnostics || [])];
    for (const arr of Object.values(state.clientDiagnostics || {})) {
      if (Array.isArray(arr)) out.push(...arr);
    }
    return out;
  }

  function formatBytes(bytes) {
    if (!Number.isFinite(bytes) || bytes < 0) return "0 B";
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  function collectUnsavedMap() {
    const map = {};
    for (const t of [...state.tabs, ...(state.rightTabs || [])]) {
      if (!t || t.kind === "package" || t.kind === "git") continue;
      const fk = t.fileKind || "text";
      if (fk !== "text" && fk !== "json" && fk !== "csv") continue;
      if (t.fileMeta?.truncated) continue;
      if (t.content !== t.savedContent) {
        map[t.path] = t.content;
      }
    }
    const cur = getActiveTab();
    if (cur && cur.kind !== "package" && cur.kind !== "git" && !cur.fileMeta?.truncated) {
      const fk = cur.fileKind || "text";
      if (fk === "text" || fk === "json" || fk === "csv") {
        map[cur.path] = cur.content;
      }
    }
    return map;
  }

  function getActiveOrLastFilePath() {
    if (state.activePath && !state.activePath.startsWith("pkg:") && !state.activePath.startsWith("git:")) {
      return state.activePath;
    }
    for (let i = state.tabs.length - 1; i >= 0; i--) {
      if (state.tabs[i].kind !== "package" && state.tabs[i].kind !== "git") return state.tabs[i].path;
    }
    return "";
  }

  // ==================== INITIALIZATION ====================
  async function bootstrap() {
    try {
      const data = await api("/api/state");
      applyFullState(data);
      if (data.defaultFile) {
        await openFile(data.defaultFile);
      }
      loadPackageCatalog();
      // Silently ensure gleam_stdlib & gleam.toml external library definitions are cached & adapted in background
      scheduleAutoHexSyncIfMissing();
    } catch (err) {
      toast("初期化エラー: " + err.message);
    }
  }

  function recordRecentWorkspace(dirPath) {
    if (!dirPath) return;
    const norm = dirPath.trim();
    if (!norm) return;
    state.recentWorkspaces = [
      norm,
      ...state.recentWorkspaces.filter((p) => p.toLowerCase() !== norm.toLowerCase()),
    ].slice(0, 12);
    try {
      localStorage.setItem("gleam_ide_recent_ws", JSON.stringify(state.recentWorkspaces));
    } catch (_) {}
  }

  function recordRecentFile(relPath) {
    if (!relPath || relPath.startsWith("pkg:") || relPath.startsWith("git:")) return;
    state.recentFiles = [
      relPath,
      ...state.recentFiles.filter((p) => p !== relPath),
    ].slice(0, 12);
    try {
      localStorage.setItem("gleam_ide_recent_files", JSON.stringify(state.recentFiles));
    } catch (_) {}
  }

  function recordNavLocation(path, line = 1, col = 1) {
    if (state.suppressNavRecord || !path) return;
    const cur = state.navHistory[state.navIndex];
    if (cur && cur.path === path && Math.abs((cur.line || 1) - line) <= 1) {
      cur.line = line;
      cur.col = col;
      return;
    }
    state.navHistory = state.navHistory.slice(0, state.navIndex + 1);
    state.navHistory.push({ path, line, col });
    if (state.navHistory.length > 60) {
      state.navHistory.shift();
    }
    state.navIndex = state.navHistory.length - 1;
    updateNavButtonsUI();
  }

  function updateNavButtonsUI() {
    const backBtn = $("btnNavBack");
    const fwdBtn = $("btnNavForward");
    if (backBtn) backBtn.disabled = state.navIndex <= 0;
    if (fwdBtn) fwdBtn.disabled = state.navIndex < 0 || state.navIndex >= state.navHistory.length - 1;
  }

  async function navigateHistoryStep(delta) {
    const nextIdx = state.navIndex + delta;
    if (nextIdx < 0 || nextIdx >= state.navHistory.length) return;
    state.navIndex = nextIdx;
    updateNavButtonsUI();
    const entry = state.navHistory[nextIdx];
    if (!entry) return;
    state.suppressNavRecord = true;
    try {
      if (entry.path === "git:center") await openGitCenter();
      else if (entry.path.startsWith("pkg:")) openPackageDetail(entry.path.slice(4));
      else await openFile(entry.path, entry.line || 1, entry.col || 1);
    } finally {
      state.suppressNavRecord = false;
    }
  }

  function syncLayoutButtonsUI() {
    const leftSidebar = $("leftSidebar");
    const leftResizer = $("leftSidebarResizer");
    const bottomPanel = $("bottomPanel");
    const bottomResizer = $("bottomPanelResizer");
    const rightInspector = $("inspectorPane");
    const rightResizer = $("rightInspectorResizer");

    const leftOpen = !leftSidebar?.classList.contains("collapsed");
    const bottomOpen = !bottomPanel?.classList.contains("hidden");
    const rightOpen = !rightInspector?.classList.contains("hidden");

    $("btnLayoutLeft")?.classList.toggle("active", leftOpen);
    $("btnLayoutBottom")?.classList.toggle("active", bottomOpen);
    $("btnLayoutRight")?.classList.toggle("active", rightOpen);
    $("btnToggleInspector")?.classList.toggle("active", rightOpen);
    $("ideActionToolbar")?.classList.toggle("hidden", !state.showActionToolbar);
    document.querySelector(".statusbar")?.classList.toggle("hidden", !state.showStatusBar);

    // Keep sashes active on collapsed edges (except in Zen Mode) so panels can be dragged back open smoothly like VS Code!
    if (leftResizer) {
      leftResizer.classList.toggle("hidden", Boolean(state.zenMode));
      leftResizer.classList.toggle("edge-collapsed", !leftOpen);
      leftResizer.title = leftOpen
        ? "ドラッグして左サイドバーの幅を調整 (左端までドラッグで折りたたみ / ダブルクリックで標準幅 272px)"
        : "右へドラッグまたはダブルクリックして左サイドバーを展開 (Ctrl+B)";
    }
    if (rightResizer) {
      rightResizer.classList.toggle("hidden", Boolean(state.zenMode));
      rightResizer.classList.toggle("edge-collapsed", !rightOpen);
      rightResizer.title = rightOpen
        ? "ドラッグして右インスペクタの幅を調整 (右端までドラッグで折りたたみ / ダブルクリックで標準幅 345px)"
        : "左へドラッグまたはダブルクリックして右インスペクタを展開 (Ctrl+Alt+B)";
    }
    if (bottomResizer) {
      bottomResizer.classList.toggle("hidden", Boolean(state.zenMode));
      bottomResizer.classList.toggle("edge-collapsed", !bottomOpen);
      bottomResizer.title = bottomOpen
        ? "ドラッグしてボトムパネルの高さを調整 (下端までドラッグで折りたたみ / ダブルクリックで標準高さ 235px)"
        : "上へドラッグまたはダブルクリックしてボトムパネルを展開 (Ctrl+J)";
    }
    applyEditorsSplitLayout();
  }

  function applyFullState(data) {
    state.workspaceDir = data.workspaceDir || state.workspaceDir;
    if (data.ideBaseDir) state.ideBaseDir = data.ideBaseDir;
    if (Array.isArray(data.siblingDirs)) state.siblingDirs = data.siblingDirs;
    if (typeof data.isNativeDesktop === "boolean") state.isNativeDesktop = data.isNativeDesktop;
    if (data.config) state.config = data.config;
    if (data.toolchain) state.toolchain = data.toolchain;
    if (data.settings) {
      state.settings = data.settings;
      applySettingsToDOM();
    }
    if (data.tree) state.tree = data.tree;
    if (data.git) state.git = data.git;
    if (data.diagnostics) state.diagnostics = data.diagnostics;
    if (data.symbolsByModule) state.symbolsByModule = data.symbolsByModule;
    if (data.targetSummary) state.targetSummary = data.targetSummary;
    if (data.tests) state.tests = data.tests;
    if (data.preview) state.preview = data.preview;

    recordRecentWorkspace(state.workspaceDir);

    const folderLeaf = (state.workspaceDir || "").replace(/[\\/]+$/, "").split(/[\\/]/).pop() || state.config.name || "Workspace";
    $("projectTitle").textContent = (folderLeaf || state.config.name || "WORKSPACE").toUpperCase();
    const pillName = $("wsFolderPillName");
    if (pillName) pillName.textContent = folderLeaf;
    const pillBtn = $("btnWorkspaceFolderPill");
    if (pillBtn) {
      pillBtn.title = `現在のワークスペース: ${state.workspaceDir}\nIDE格納場所: ${state.ideBaseDir || "(自動)"}\nクリックしてIDE格納場所から別ディレクトリを選択 (Ctrl+O)`;
    }
    const ccLabel = $("cmdCenterLabel");
    if (ccLabel) {
      ccLabel.textContent = `${folderLeaf} — ファイル・シンボル・コマンド検索`;
    }

    renderTargetModeUI();
    renderFileTree();
    renderGitPanel();
    renderDiagnostics();
    renderOutlineAndCompat();
    renderTestsList();
    renderCompiledInspector();
    renderRuntimeInspector();
    renderStatusBar();
    syncLayoutButtonsUI();
    syncNativeWindowTitle();
  }

  // ==================== VS CODE QUICK INPUT & CONFIRM MODALS (NO BROWSER ALERTS) ====================
  function askInputModal({ title = "入力", label = "", defaultValue = "", placeholder = "" }) {
    return new Promise((resolve) => {
      const overlay = $("quickInputModal");
      const input = $("qiInput");
      $("qiTitle").textContent = title;
      $("qiLabel").textContent = label;
      input.value = defaultValue;
      input.placeholder = placeholder;
      overlay.classList.remove("hidden");

      const finish = (val) => {
        overlay.classList.add("hidden");
        input.onkeydown = null;
        $("qiOkBtn").onclick = null;
        $("qiCancelBtn").onclick = null;
        $("qiCloseBtn").onclick = null;
        resolve(val);
      };

      $("qiOkBtn").onclick = () => finish(input.value.trim());
      $("qiCancelBtn").onclick = () => finish(null);
      $("qiCloseBtn").onclick = () => finish(null);
      input.onkeydown = (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          finish(input.value.trim());
        } else if (e.key === "Escape") {
          e.preventDefault();
          finish(null);
        }
      };

      requestAnimationFrame(() => {
        input.focus();
        input.select();
      });
    });
  }

  function askConfirmModal({ title = "確認", message = "", okLabel = "OK", danger = false }) {
    return new Promise((resolve) => {
      const overlay = $("quickConfirmModal");
      const okBtn = $("qcOkBtn");
      $("qcTitle").textContent = title;
      $("qcMessage").textContent = message;
      okBtn.textContent = okLabel;
      okBtn.style.background = danger ? "var(--err-red)" : "";
      okBtn.style.borderColor = danger ? "var(--err-red)" : "";
      overlay.classList.remove("hidden");

      const finish = (confirmed) => {
        overlay.classList.add("hidden");
        okBtn.onclick = null;
        $("qcCancelBtn").onclick = null;
        $("qcCloseBtn").onclick = null;
        resolve(confirmed);
      };

      okBtn.onclick = () => finish(true);
      $("qcCancelBtn").onclick = () => finish(false);
      $("qcCloseBtn").onclick = () => finish(false);
      okBtn.focus();
    });
  }

  function syncNativeWindowTitle() {
    const cur = getActiveTab();
    const modeLabel = state.config.target === "javascript" ? "JavaScript Mode" : "BEAM Mode";
    let prefix = "";
    if (cur) {
      if (cur.kind === "package") {
        prefix = `Hex: ${cur.pkgName} — `;
      } else if (cur.kind === "git") {
        prefix = `Git: ${state.git?.repo?.name || state.config.name || "Repository"} — `;
      } else {
        const dirty = isTabDirty(cur) ? "● " : "";
        prefix = `${dirty}${cur.path.split("/").pop()} — `;
      }
    }
    const fullTitle = `${prefix}${state.config.name || "Workspace"} [${modeLabel}] — Gleam Studio IDE`;
    if (fullTitle === lastSyncedWindowTitle) return;
    lastSyncedWindowTitle = fullTitle;
    document.title = fullTitle;
    if (state.isNativeDesktop) {
      clearTimeout(winTitleTimer);
      winTitleTimer = setTimeout(() => {
        api("/api/desktop/window", { body: { action: "title", title: fullTitle } }).catch(() => {});
      }, 250);
    }
  }

  async function revealInExplorer(relPath = "") {
    await api("/api/desktop/reveal", { body: { path: relPath } }).catch(() => {});
  }

  function applySettingsToDOM() {
    const s = state.settings;
    document.documentElement.setAttribute("data-theme", s.theme || "vscode-dark");
    document.documentElement.style.setProperty("--editor-font-size", (s.fontSize || 14) + "px");
    document.documentElement.style.setProperty("--editor-line-height", Math.round((s.fontSize || 14) * 1.5) + "px");
    minimap.classList.toggle("hidden", !s.minimap);
    if (secMinimap) secMinimap.classList.toggle("hidden", !s.minimap);
    const wrapOn = Boolean(s.wordWrap);
    $("primaryStage")?.classList.toggle("word-wrap", wrapOn);
    $("secondaryStage")?.classList.toggle("word-wrap", wrapOn);
    textarea.setAttribute("wrap", wrapOn ? "soft" : "off");
    secTextarea?.setAttribute("wrap", wrapOn ? "soft" : "off");
    const themeNames = {
      "vscode-dark": "🎨 VS Code Dark",
      "one-dark": "🎨 One Dark",
      "catppuccin": "🎨 Catppuccin",
      "lucy-dark": "🎨 Gleam Rose",
      "github-light": "🎨 VS Code Light",
    };
    $("stTheme").textContent = themeNames[s.theme] || "🎨 VS Code Dark";
    syncLayoutButtonsUI();
  }

  // ==================== TARGET MODE SWITCHING (JS <-> BEAM) ====================
  function renderTargetModeUI() {
    const isJS = state.config.target === "javascript";
    $("btnModeBeam").classList.toggle("active", !isJS);
    $("btnModeJS").classList.toggle("active", isJS);
    $("jsRuntimeControls").classList.toggle("hidden", !isJS);
    $("jsRuntimeSelect").value = state.config.jsRuntime || "nodejs";
    $("chkTsDecls").checked = state.config.typescriptDeclarations !== false;

    if (isJS) {
      $("stTargetMode").textContent = `🟨 Target: JavaScript (${state.config.jsRuntime || "nodejs"})`;
      $("stTargetMode").style.color = "var(--js-text)";
      $("tabCompiledTitle").textContent = "変換コード (.mjs)";
      $("tabRuntimeTitle").textContent = "JS ランタイム";
    } else {
      $("stTargetMode").textContent = "⚡ Target: BEAM (erlang)";
      $("stTargetMode").style.color = "var(--text-main)";
      $("tabCompiledTitle").textContent = "変換コード (.erl)";
      $("tabRuntimeTitle").textContent = "BEAM プロセス";
    }
  }

  async function switchTargetMode(target, jsRuntimeOverride, tsDeclsOverride) {
    try {
      state.peekOtherTarget = false;
      const body = {
        target,
        jsRuntime: jsRuntimeOverride || $("jsRuntimeSelect").value || state.config.jsRuntime,
        typescriptDeclarations: tsDeclsOverride !== undefined ? tsDeclsOverride : $("chkTsDecls").checked,
        activeFile: getActiveOrLastFilePath(),
        unsaved: collectUnsavedMap(),
      };
      const res = await api("/api/target", { body });
      state.config = res.config;
      state.diagnostics = res.diagnostics || [];
      state.targetSummary = res.targetSummary;
      state.symbolsByModule = res.symbolsByModule || {};
      state.tests = res.tests || [];
      if (res.preview) state.preview = res.preview;

      // Refresh open gleam.toml tab if open
      const tomlTab = state.tabs.find((t) => t.path === "gleam.toml");
      if (tomlTab && res.gleamToml) {
        tomlTab.content = res.gleamToml;
        tomlTab.savedContent = res.gleamToml;
        if (state.activePath === "gleam.toml") {
          textarea.value = res.gleamToml;
        }
      }

      renderTargetModeUI();
      renderTabs();
      renderEditorLayer();
      renderDiagnostics();
      renderOutlineAndCompat();
      renderTestsList();
      renderCompiledInspector();
      renderRuntimeInspector();
      renderStatusBar();
      renderInstalledPackages();
      renderCatalogPackages();
      const curTab = getActiveTab();
      if (curTab && curTab.kind === "package") {
        renderPackageDetailView(curTab.pkgName);
      }

      const label = state.config.target === "javascript"
        ? `🟨 JavaScript モード (${state.config.jsRuntime}) に切り替えました`
        : "⚡ BEAM (Erlang/OTP) モードに切り替えました";
      toast(label);
    } catch (err) {
      toast("ターゲット切替エラー: " + err.message);
    }
  }

  // ==================== FILE EXPLORER & TABS ====================
  function fileIcon(name, isDir, open) {
    if (isDir) return open ? "📂" : "📁";
    const lower = (name || "").toLowerCase();
    if (lower.endsWith(".gleam")) return "✦";
    if (lower === "gleam.toml" || lower.endsWith(".toml")) return "⚙";
    if (lower.endsWith(".pdf")) return "📕";
    if (lower.endsWith(".csv") || lower.endsWith(".tsv")) return "📊";
    if (lower.endsWith(".json") || lower.endsWith(".webmanifest")) return "{}";
    if (/\.(exe|dll|syso|sys|obj|bin|wasm|beam)$/.test(lower)) return "⚙";
    if (/\.(png|jpg|jpeg|gif|webp|svg|ico|bmp)$/.test(lower)) return "🖼";
    if (lower.endsWith(".mjs") || lower.endsWith(".js") || lower.endsWith(".cjs") || lower.endsWith(".jsx")) return "🟨";
    if (lower.endsWith(".d.ts") || lower.endsWith(".ts") || lower.endsWith(".tsx")) return "🔷";
    if (lower.endsWith(".erl") || lower.endsWith(".hrl") || lower.endsWith(".app") || lower.endsWith(".app.src")) return "⚡";
    if (lower.endsWith(".md")) return "📘";
    return "📄";
  }

  function renderFileTree() {
    const container = $("fileTree");
    container.innerHTML = "";
    if (!state.tree || !state.tree.children) return;
    for (const child of state.tree.children) {
      renderTreeNode(container, child, 0);
    }
    refreshSecondaryFileSelect();
  }

  function updateFileTreeActiveSelection() {
    const container = $("fileTree");
    if (!container) return;
    container.querySelectorAll(".tree-row.active").forEach((el) => el.classList.remove("active"));
    if (state.activePath) {
      container.querySelectorAll(".tree-row").forEach((el) => {
        if (el.dataset.treePath === state.activePath) el.classList.add("active");
      });
    }
  }

  function renderTreeNode(container, node, depth) {
    const row = document.createElement("div");
    row.className = "tree-row" + (node.path === state.activePath ? " active" : "");
    row.dataset.treePath = node.path || "";
    row.style.paddingLeft = (10 + depth * 14) + "px";

    const isCollapsed = state.collapsedDirs.has(node.path);
    const ico = document.createElement("span");
    ico.textContent = fileIcon(node.name, node.isDir, !isCollapsed);
    if (node.name.endsWith(".gleam")) ico.style.color = "var(--gleam-star)";

    const lbl = document.createElement("span");
    lbl.className = "tree-label";
    lbl.textContent = node.name;

    row.append(ico, lbl);

    if (node.gitStatus) {
      const gt = document.createElement("span");
      gt.className = `git-tag ${node.gitStatus}`;
      gt.textContent = node.gitStatus;
      row.appendChild(gt);
    }

    if (!node.isDir && node.path) {
      row.draggable = true;
      row.addEventListener("dragstart", (e) => {
        state.dragTabPayload = { source: "tree", path: node.path };
        if (e.dataTransfer) {
          e.dataTransfer.effectAllowed = "copyMove";
          e.dataTransfer.setData("text/plain", node.path);
        }
      });
      row.addEventListener("dragend", () => {
        state.dragTabPayload = null;
        hideSplitDropOverlays();
      });
    }

    row.addEventListener("click", () => {
      if (node.isDir) {
        if (isCollapsed) state.collapsedDirs.delete(node.path);
        else state.collapsedDirs.add(node.path);
        renderFileTree();
      } else {
        openFile(node.path);
      }
    });

    row.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      showFileContextMenu(e.clientX, e.clientY, node);
    });

    container.appendChild(row);

    if (node.isDir && !isCollapsed && node.children) {
      for (const ch of node.children) {
        renderTreeNode(container, ch, depth + 1);
      }
    }
  }

  // Reusable VS Code-style Context Menu Renderer (labels, keyboard shortcuts, separators, disabled states, viewport clamping)
  function showVSCodeContextMenu(x, y, entries) {
    const menu = $("contextMenu");
    if (!menu) return;
    closeAllTopMenus();
    menu.innerHTML = "";

    for (const item of entries) {
      if (!item) continue;
      if (item.sep) {
        if (menu.lastElementChild && !menu.lastElementChild.classList.contains("ctx-sep")) {
          const hr = document.createElement("hr");
          hr.className = "ctx-sep";
          menu.appendChild(hr);
        }
        continue;
      }
      const isDisabled = typeof item.disabled === "function" ? Boolean(item.disabled()) : Boolean(item.disabled);
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "ctx-item" + (isDisabled ? " disabled" : "");

      const leftSpan = document.createElement("span");
      leftSpan.className = "ctx-left";
      leftSpan.textContent = item.label || "";
      btn.appendChild(leftSpan);

      if (item.kb) {
        const kbSpan = document.createElement("span");
        kbSpan.className = "ctx-kb";
        kbSpan.textContent = item.kb;
        btn.appendChild(kbSpan);
      }

      btn.onclick = (ev) => {
        ev.stopPropagation();
        if (isDisabled) return;
        menu.classList.add("hidden");
        if (typeof item.run === "function") item.run();
      };
      menu.appendChild(btn);
    }

    if (menu.lastElementChild && menu.lastElementChild.classList.contains("ctx-sep")) {
      menu.lastElementChild.remove();
    }

    menu.style.left = Math.max(6, x) + "px";
    menu.style.top = Math.max(6, y) + "px";
    menu.classList.remove("hidden");

    requestAnimationFrame(() => {
      const rect = menu.getBoundingClientRect();
      const clampedX = Math.max(6, Math.min(x, window.innerWidth - rect.width - 8));
      const clampedY = Math.max(6, Math.min(y, window.innerHeight - rect.height - 8));
      menu.style.left = clampedX + "px";
      menu.style.top = clampedY + "px";
    });
  }

  function copySpecificFilePath(relPath, relative = false) {
    if (!relPath || relPath.startsWith("pkg:") || relPath.startsWith("git:")) return;
    const text = relative
      ? relPath
      : `${(state.workspaceDir || "").replace(/[\\/]+$/, "")}\\${relPath.replace(/\//g, "\\")}`;
    navigator.clipboard?.writeText(text);
    toast(`パスをコピーしました: ${text}`);
  }

  function revealFileInSidebarTree(relPath) {
    if (!relPath || relPath.startsWith("pkg:") || relPath.startsWith("git:")) return;
    const parts = relPath.split("/");
    let acc = "";
    for (let i = 0; i < parts.length - 1; i++) {
      acc = acc ? `${acc}/${parts[i]}` : parts[i];
      state.collapsedDirs.delete(acc);
    }
    activateSidebar("explorer");
    renderFileTree();
    requestAnimationFrame(() => {
      const container = $("fileTree");
      if (!container) return;
      container.querySelectorAll(".tree-row").forEach((el) => {
        if (el.dataset.treePath === relPath) {
          el.classList.add("active");
          el.scrollIntoView({ block: "nearest" });
        }
      });
    });
  }

  function isRunnableFilePath(relPath) {
    if (!relPath || relPath.startsWith("pkg:") || relPath.startsWith("git:")) return false;
    const lower = relPath.toLowerCase();
    return (
      lower.endsWith(".gleam") ||
      lower.endsWith(".mjs") ||
      lower.endsWith(".js") ||
      lower.endsWith(".cjs") ||
      lower.endsWith(".erl") ||
      lower === "gleam.toml" ||
      lower.endsWith("/gleam.toml")
    );
  }

  function showFileContextMenu(x, y, node) {
    const items = [];
    if (!node.isDir) {
      const canRun = isRunnableFilePath(node.path);
      const lowerNodePath = (node.path || "").toLowerCase();
      const isGleam = lowerNodePath.endsWith(".gleam");
      const activeTargetName = lowerNodePath.endsWith(".erl")
        ? "Erlang / BEAM"
        : /\.(mjs|js|cjs)$/.test(lowerNodePath)
        ? "JavaScript"
        : state.config.target === "javascript"
        ? "JavaScript"
        : "BEAM";
      items.push(
        {
          label: `▶ このファイルを実行 (Run — ${activeTargetName})`,
          disabled: !canRun,
          run: () => runFile(node.path),
        }
      );
      if (isGleam) {
        const altTarget = state.config.target === "javascript" ? "erlang" : "javascript";
        const altLabel = altTarget === "javascript"
          ? "🟨 JavaScript モードでこのファイルを実行"
          : "⚡ BEAM モードでこのファイルを実行";
        items.push(
          { label: altLabel, run: () => runFile(node.path, altTarget) },
          { label: "🐞 このファイルをデバッグ実行", run: () => startDebugging(node.path) }
        );
      }
      items.push(
        { sep: true },
        { label: "プライマリ エディターで開く", run: () => openFile(node.path) },
        { label: "右側に分割して開く (左右2画面)", kb: "Ctrl+\\", run: () => splitEditorInDirection("right", node.path) },
        { label: "下側に分割して開く (上下2画面)", run: () => splitEditorInDirection("down", node.path) },
        { label: "🔢 Hex バイナリエディタで開く", run: () => openFile(node.path, 0, 1, { forceHex: true }) },
        { sep: true },
        { label: "パスのコピー", kb: "Shift+Alt+C", run: () => copySpecificFilePath(node.path, false) },
        { label: "相対パスのコピー", run: () => copySpecificFilePath(node.path, true) },
        { label: "エクスプローラーで表示", kb: "Shift+Alt+R", run: () => revealInExplorer(node.path) },
        { sep: true },
        {
          label: "複製を作成",
          run: async () => {
            const res = await api("/api/files/duplicate", { body: { path: node.path } });
            state.tree = res.tree;
            renderFileTree();
            openFile(res.path);
          },
        }
      );
    } else {
      items.push(
        { label: "新しいファイル...", run: () => promptNewFile(node.path + "/") },
        { label: "新しいフォルダー...", run: () => promptNewFolder(node.path + "/") },
        { sep: true },
        { label: "パスのコピー", run: () => copySpecificFilePath(node.path, false) },
        { label: "相対パスのコピー", run: () => copySpecificFilePath(node.path, true) },
        { label: "エクスプローラーで表示", run: () => revealInExplorer(node.path) }
      );
    }

    items.push(
      { sep: true },
      {
        label: "名前の変更...",
        run: async () => {
          const next = await askInputModal({
            title: "ファイル / フォルダー名の変更",
            label: "新しいパスを入力してください:",
            defaultValue: node.path,
          });
          if (!next || next === node.path) return;
          const res = await api("/api/files/rename", { body: { oldPath: node.path, newPath: next } });
          state.tree = res.tree;
          for (const list of [state.tabs, state.rightTabs]) {
            const tab = list.find((t) => t.path === node.path);
            if (tab) tab.path = next;
          }
          if (state.activePath === node.path) state.activePath = next;
          if (state.secondaryPath === node.path) state.secondaryPath = next;
          renderFileTree();
          renderTabs();
          if (state.splitOpen) renderSecondarySplit();
        },
      },
      {
        label: "削除...",
        run: async () => {
          const ok = await askConfirmModal({
            title: "削除の確認",
            message: `'${node.path}' をディスクから削除してもよろしいですか？`,
            okLabel: "削除する",
            danger: true,
          });
          if (!ok) return;
          const res = await api("/api/files/delete", { body: { path: node.path } });
          state.tree = res.tree;
          state.diagnostics = res.diagnostics || [];
          delete state.clientDiagnostics[node.path];
          await closeTab(node.path, true);
          await closeRightTab(node.path, true);
          renderFileTree();
          renderDiagnostics();
        },
      }
    );

    showVSCodeContextMenu(x, y, items);
  }

  function getActiveTab() {
    return state.tabs.find((t) => t.path === state.activePath) || null;
  }

  function getRightActiveTab() {
    return state.rightTabs.find((t) => t.path === state.secondaryPath) || null;
  }

  function setFocusedEditorGroup(group) {
    state.focusedEditorGroup = group === "right" ? "right" : "left";
    $("leftEditorGroup")?.classList.toggle("focused-group", state.focusedEditorGroup === "left");
    $("secondaryEditorPane")?.classList.toggle("focused-group", state.focusedEditorGroup === "right");
  }

  function setEditorOrPackageSurface(isPackageView) {
    const primaryPane = $("primaryEditorPane");
    if (isPackageView) {
      primaryPane.classList.add("hidden");
      $("specialFileView").classList.add("hidden");
      $("gitCenterView").classList.add("hidden");
      $("fileModeBar").classList.add("hidden");
      $("packageDetailView").classList.remove("hidden");
      if (findState.open && findState.group === "left") closeFindWidget({ focusEditor: false });
      $("quickFixBar").classList.add("hidden");
      return;
    }
    $("packageDetailView").classList.add("hidden");
    const cur = getActiveTab();
    updateWorkspaceSurface(cur);
  }

  function updateWorkspaceSurface(tab) {
    const primaryPane = $("primaryEditorPane");
    const pkgView = $("packageDetailView");
    const specialView = $("specialFileView");
    const gitView = $("gitCenterView");
    const modeBar = $("fileModeBar");
    const hideLeftFindIfOpen = () => {
      if (findState.open && findState.group === "left") {
        closeFindWidget({ focusEditor: false });
      }
    };

    if (!tab) {
      pkgView.classList.add("hidden");
      specialView.classList.add("hidden");
      gitView.classList.add("hidden");
      modeBar.classList.add("hidden");
      primaryPane.classList.remove("hidden");
      return;
    }

    if (tab.kind === "package") {
      primaryPane.classList.add("hidden");
      specialView.classList.add("hidden");
      gitView.classList.add("hidden");
      modeBar.classList.add("hidden");
      pkgView.classList.remove("hidden");
      hideLeftFindIfOpen();
      $("quickFixBar").classList.add("hidden");
      return;
    }

    if (tab.kind === "git") {
      primaryPane.classList.add("hidden");
      pkgView.classList.add("hidden");
      specialView.classList.add("hidden");
      modeBar.classList.add("hidden");
      hideLeftFindIfOpen();
      $("quickFixBar").classList.add("hidden");
      gitView.classList.remove("hidden");
      renderGitCenterView();
      return;
    }

    pkgView.classList.add("hidden");
    gitView.classList.add("hidden");
    const fk = tab.fileKind || "text";

    // 1. Hex / Binary / Executable (.exe, .dll, etc.) or explicit Hex override
    if (tab.forceHex || fk === "binary") {
      primaryPane.classList.add("hidden");
      modeBar.classList.add("hidden");
      hideLeftFindIfOpen();
      $("quickFixBar").classList.add("hidden");
      specialView.classList.remove("hidden");
      renderBinaryHexSurface(tab);
      return;
    }

    // 2. Embedded PDF Reference Viewer
    if (fk === "pdf") {
      primaryPane.classList.add("hidden");
      modeBar.classList.add("hidden");
      hideLeftFindIfOpen();
      $("quickFixBar").classList.add("hidden");
      specialView.classList.remove("hidden");
      renderPdfSurface(tab);
      return;
    }

    // 3. Image Viewer
    if (fk === "image") {
      primaryPane.classList.add("hidden");
      modeBar.classList.add("hidden");
      hideLeftFindIfOpen();
      $("quickFixBar").classList.add("hidden");
      specialView.classList.remove("hidden");
      renderImageSurface(tab);
      return;
    }

    // 4. Rainbow CSV (Table Mode vs Raw Rainbow Text Mode)
    if (fk === "csv") {
      renderFileModeBar(tab);
      if (tab.csvMode !== "raw") {
        primaryPane.classList.add("hidden");
        hideLeftFindIfOpen();
        $("quickFixBar").classList.add("hidden");
        specialView.classList.remove("hidden");
        renderCsvTableSurface(tab);
      } else {
        specialView.classList.add("hidden");
        primaryPane.classList.remove("hidden");
      }
      return;
    }

    // 5. Strict Live JSON Validator + Code Editor
    if (fk === "json") {
      specialView.classList.add("hidden");
      primaryPane.classList.remove("hidden");
      updateJSONValidationForTab(tab);
      return;
    }

    // 6. Large Text (> 1MB safety cap), JS/Erlang Grammar & Lint Bar, or Standard Code Editor (.gleam, .toml, .md...)
    specialView.classList.add("hidden");
    primaryPane.classList.remove("hidden");
    if (fk === "large_text" || tab.fileMeta?.truncated || isJSErlangFilePath(tab.path)) {
      renderFileModeBar(tab);
    } else {
      modeBar.classList.add("hidden");
    }
  }

  async function openFile(path, jumpLine = 0, jumpCol = 1, opts = {}) {
    if (path && path.startsWith("pkg:")) {
      openPackageDetail(path.slice(4));
      return;
    }
    if (path === "git:center") {
      openGitCenter();
      return;
    }
    saveCurrentTabScroll();

    let tab = state.tabs.find((t) => t.path === path);
    if (!tab) {
      const existingRight = state.rightTabs.find((t) => t.path === path);
      if (existingRight) {
        tab = { ...existingRight, pinned: false, scrollTop: 0, scrollLeft: 0, selectionStart: 0 };
        if (opts.forceHex !== undefined) tab.forceHex = Boolean(opts.forceHex);
      } else {
        const res = await api(`/api/files/read?path=${encodeURIComponent(path)}`);
        const contentStr = typeof res.content === "string" ? res.content : "";
        tab = {
          kind: "file",
          path: res.path,
          pinned: false,
          fileKind: res.kind || "text",
          fileMeta: {
            size: res.size || 0,
            ext: res.ext || "",
            mimeType: res.mimeType || "",
            truncated: Boolean(res.truncated),
            sha256: res.sha256 || "",
            pdfPages: res.pdfPages || 0,
            pe: res.pe || null,
          },
          content: contentStr,
          savedContent: contentStr,
          scrollTop: 0,
          scrollLeft: 0,
          selectionStart: 0,
          csvMode: "table", // "table" | "raw"
          csvSep: detectCSVSeparator(res.path, contentStr),
          csvFilter: "",
          csvPage: 0,
          hexOffset: 0,
          hexTotalSize: res.size || 0,
          hexBytes: null,
          hexSelectedOffset: 0,
          hexPendingNibble: null,
          hexSearch: "",
          hexPatches: new Map(),
          forceHex: Boolean(opts.forceHex),
          rawBust: Date.now(),
        };
      }
      state.tabs.push(tab);
    } else if (opts.forceHex !== undefined) {
      tab.forceHex = Boolean(opts.forceHex);
    }

    setFocusedEditorGroup("left");

    state.activePath = tab.path;
    recordRecentFile(tab.path);
    recordNavLocation(tab.path, jumpLine > 0 ? jumpLine : 1, jumpCol || 1);
    updateLanguageBadge(tab.path, tab);

    // If Binary / EXE or forceHex and hex page isn't loaded yet, fetch first 4KB page in O(1)
    if ((tab.fileKind === "binary" || tab.forceHex) && !tab.hexBytes) {
      await loadHexPage(tab, tab.hexOffset || 0, false);
    }

    const usesCodeEditor = isTabUsingCodeEditor(tab);
    if (usesCodeEditor) {
      textarea.value = tab.content;
    } else {
      // Clear huge/stale text from hidden textarea so DOM stays featherweight
      textarea.value = "";
    }

    updateWorkspaceSurface(tab);
    renderTabs();
    updateFileTreeActiveSelection();
    if ($("panel-packages")?.classList.contains("active")) {
      renderInstalledPackages();
      renderCatalogPackages();
    }

    if (usesCodeEditor) {
      renderEditorLayer();
      textarea.scrollTop = tab.scrollTop || 0;
      textarea.scrollLeft = tab.scrollLeft || 0;
      syncEditorScroll();
      requestAnimationFrame(syncEditorScroll);
      if (jumpLine > 0) {
        jumpToLineCol(jumpLine, jumpCol);
      } else {
        textarea.focus();
        updateCursorStatus();
      }
    } else {
      renderSimpleBreadcrumbs(tab);
      $("stCursor").textContent = tab.fileKind === "binary" || tab.forceHex
        ? `Offset 0x${(tab.hexSelectedOffset || 0).toString(16).toUpperCase().padStart(8, "0")}`
        : formatBytes(tab.fileMeta?.size || 0);
    }

    if (tab.path.endsWith(".gleam") || tab.path === "gleam.toml") {
      triggerLiveAnalyze();
    } else if (isJSErlangFilePath(tab.path)) {
      runLangAnalyzeNow(tab.path, tab.content);
    }
    if (findState.open && findState.group === "left" && usesCodeEditor) {
      findState.inSelection = false;
      findState.selectionRange = null;
      findState.anchorOffset = 0;
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: false });
    }
    if (state.splitOpen) renderSecondarySplit();
  }

  function renderSimpleBreadcrumbs(tab) {
    const bc = $("breadcrumbs");
    if (!tab) {
      bc.textContent = "";
      return;
    }
    const parts = [state.config.name, ...tab.path.split("/")];
    bc.innerHTML = parts.map((p) => `<span>${escapeHTML(p)}</span>`).join('<span style="opacity:0.45">›</span>');
    $("quickFixBar").classList.add("hidden");
  }

  function saveCurrentTabScroll() {
    const cur = getActiveTab();
    if (isTabUsingCodeEditor(cur)) {
      cur.scrollTop = textarea.scrollTop;
      cur.scrollLeft = textarea.scrollLeft;
      cur.selectionStart = textarea.selectionStart;
    }
  }

  function pushClosedTabHistory(tab, group) {
    if (!tab) return;
    state.closedTabsHistory = state.closedTabsHistory.filter((h) => !(h.path === tab.path && h.group === group));
    state.closedTabsHistory.push({
      path: tab.path,
      kind: tab.kind || "file",
      pkgName: tab.pkgName || "",
      group: group || "left",
    });
    if (state.closedTabsHistory.length > 30) {
      state.closedTabsHistory.shift();
    }
  }

  async function reopenLastClosedTab(preferredGroup = null) {
    if (state.closedTabsHistory.length === 0) {
      toast("最近閉じたタブはありません");
      return;
    }
    const last = state.closedTabsHistory.pop();
    const grp = preferredGroup || last.group || "left";
    if (last.kind === "package") {
      openPackageDetail(last.pkgName);
    } else if (last.kind === "git") {
      openGitCenter();
    } else if (grp === "right") {
      await openInSecondarySplit(last.path);
    } else {
      await openFile(last.path);
    }
  }

  async function closeTab(path, force = false) {
    const idx = state.tabs.findIndex((t) => t.path === path);
    if (idx < 0) return true;
    const tab = state.tabs[idx];
    const alsoOpenOnRight = state.splitOpen && state.rightTabs.some((rt) => rt.path === path);
    if (!force && !alsoOpenOnRight && isTabDirty(tab)) {
      const ok = await askConfirmModal({
        title: "未保存の変更",
        message: `'${tab.path}' には未保存の変更があります。保存せずに閉じますか？`,
        okLabel: "保存せず閉じる",
        danger: true,
      });
      if (!ok) return false;
    }
    if (!alsoOpenOnRight && tab.fileKind === "json" && tab.content !== tab.savedContent) {
      const savedCheck = validateJSONStrict(tab.savedContent || "");
      if (savedCheck.valid) delete state.clientDiagnostics[tab.path];
    }
    if (!alsoOpenOnRight && isJSErlangFilePath(tab.path) && tab.content !== tab.savedContent) {
      delete state.clientDiagnostics[tab.path];
      runLangAnalyzeNow(tab.path, tab.savedContent || "");
    }
    pushClosedTabHistory(tab, "left");
    state.tabs.splice(idx, 1);
    if (state.activePath === path) {
      const next = state.tabs[idx] || state.tabs[idx - 1] || null;
      if (next) {
        if (next.kind === "package") openPackageDetail(next.pkgName);
        else if (next.kind === "git") openGitCenter();
        else await openFile(next.path);
      } else {
        state.activePath = "";
        updateWorkspaceSurface(null);
        textarea.value = "";
        renderTabs();
        renderEditorLayer();
      }
    } else {
      renderTabs();
    }
    renderDiagnostics();
    return true;
  }

  async function closeRightTab(path, force = false) {
    const idx = state.rightTabs.findIndex((t) => t.path === path);
    if (idx < 0) return true;
    const tab = state.rightTabs[idx];
    const alsoOpenOnLeft = state.tabs.some((lt) => lt.path === path);
    if (!force && !alsoOpenOnLeft && isTabDirty(tab)) {
      const ok = await askConfirmModal({
        title: "未保存の変更",
        message: `'${tab.path}' には未保存の変更があります。保存せずに閉じますか？`,
        okLabel: "保存せず閉じる",
        danger: true,
      });
      if (!ok) return false;
    }
    pushClosedTabHistory(tab, "right");
    state.rightTabs.splice(idx, 1);
    if (state.rightTabs.length === 0 && state.secondaryMode === "file") {
      state.secondaryPath = "";
      state.splitOpen = false;
      setFocusedEditorGroup("left");
      await renderSecondarySplit();
      renderTabs();
      return true;
    }
    if (state.secondaryPath === path) {
      const next = state.rightTabs[idx] || state.rightTabs[idx - 1] || null;
      state.secondaryPath = next ? next.path : "";
    }
    await renderSecondarySplit();
    return true;
  }

  function getGroupTabs(group) {
    return group === "right" ? state.rightTabs : state.tabs;
  }

  async function closeTabsBatch(group, predicate) {
    const list = [...getGroupTabs(group)];
    for (const t of list) {
      if (predicate(t)) {
        const closed = group === "right"
          ? await closeRightTab(t.path, false)
          : await closeTab(t.path, false);
        if (!closed) break;
      }
    }
  }

  async function closeOtherTabs(group, keepPath) {
    await closeTabsBatch(group, (t) => t.path !== keepPath && !t.pinned);
  }

  async function closeTabsToRight(group, anchorPath) {
    const list = getGroupTabs(group);
    const idx = list.findIndex((t) => t.path === anchorPath);
    if (idx < 0) return;
    const targets = list.slice(idx + 1).filter((t) => !t.pinned).map((t) => t.path);
    for (const p of targets) {
      const ok = group === "right" ? await closeRightTab(p, false) : await closeTab(p, false);
      if (!ok) break;
    }
  }

  async function closeTabsToLeft(group, anchorPath) {
    const list = getGroupTabs(group);
    const idx = list.findIndex((t) => t.path === anchorPath);
    if (idx <= 0) return;
    const targets = list.slice(0, idx).filter((t) => !t.pinned).map((t) => t.path);
    for (const p of targets) {
      const ok = group === "right" ? await closeRightTab(p, false) : await closeTab(p, false);
      if (!ok) break;
    }
  }

  async function closeSavedTabs(group = null) {
    const grp = group || state.focusedEditorGroup || "left";
    await closeTabsBatch(grp, (t) => !t.pinned && !isTabDirty(t));
  }

  async function closeAllTabsInGroup(group) {
    const targets = getGroupTabs(group).map((t) => t.path);
    for (const p of targets) {
      const ok = group === "right" ? await closeRightTab(p, false) : await closeTab(p, false);
      if (!ok) break;
    }
  }

  function togglePinTab(group, path) {
    const list = getGroupTabs(group);
    const idx = list.findIndex((t) => t.path === path);
    if (idx < 0) return;
    const tab = list[idx];
    tab.pinned = !tab.pinned;
    list.splice(idx, 1);
    if (tab.pinned) {
      let insertAt = 0;
      while (insertAt < list.length && list[insertAt].pinned) insertAt++;
      list.splice(insertAt, 0, tab);
    } else {
      let insertAt = 0;
      while (insertAt < list.length && list[insertAt].pinned) insertAt++;
      list.splice(insertAt, 0, tab);
    }
    if (group === "right") renderSecondaryTabs();
    else renderTabs();
  }

  async function moveTabToOtherSide(path, fromGroup) {
    if (!path || path.startsWith("pkg:") || path.startsWith("git:")) return;
    if (fromGroup === "left") {
      await openInSecondarySplit(path);
      // Only remove from Left if Left has another tab (e.g. File B remains on Left, File A moves to Right!)
      if (state.tabs.length > 1) {
        await closeTab(path, true);
      }
      setFocusedEditorGroup("right");
    } else {
      await openFile(path);
      await closeRightTab(path, true);
      setFocusedEditorGroup("left");
    }
  }

  async function swapLeftAndRightEditors() {
    if (!state.splitOpen || state.secondaryMode !== "file") {
      toast("2画面分割モード時に左右のファイルを入れ替えられます");
      return;
    }
    const leftTab = getActiveTab();
    const rightPath = state.secondaryPath;
    if (!leftTab || leftTab.kind === "package" || leftTab.kind === "git" || !rightPath) {
      toast("左右両方にファイルを開いた状態で実行してください");
      return;
    }
    const leftPath = leftTab.path;
    if (leftPath === rightPath) {
      // If both sides show the same file and another tab exists, pick the other tab for left!
      const alt = state.tabs.find((t) => t.kind !== "package" && t.kind !== "git" && t.path !== rightPath)
        || state.rightTabs.find((t) => t.path !== leftPath);
      if (alt) {
        await openFile(alt.path);
        toast(`左: ${alt.path.split("/").pop()} ⇄ 右: ${rightPath.split("/").pop()}`);
      }
      return;
    }
    saveCurrentTabScroll();
    saveSecondaryTabScroll();

    // Swap tab membership cleanly if each file lived exclusively on one side
    const leftHadRight = state.tabs.some((t) => t.path === rightPath);
    const rightHadLeft = state.rightTabs.some((t) => t.path === leftPath);

    await openFile(rightPath);
    await openInSecondarySplit(leftPath);

    if (!leftHadRight && state.tabs.length > 1) {
      const oldLeftIdx = state.tabs.findIndex((t) => t.path === leftPath && !t.pinned);
      if (oldLeftIdx >= 0 && state.activePath !== leftPath) {
        state.tabs.splice(oldLeftIdx, 1);
      }
    }
    if (!rightHadLeft && state.rightTabs.length > 1) {
      const oldRightIdx = state.rightTabs.findIndex((t) => t.path === rightPath && !t.pinned);
      if (oldRightIdx >= 0 && state.secondaryPath !== rightPath) {
        state.rightTabs.splice(oldRightIdx, 1);
      }
    }
    renderTabs();
    await renderSecondarySplit();
    toast(`左右を入れ替えました — 左: ${rightPath.split("/").pop()}  |  右: ${leftPath.split("/").pop()}`);
  }

  function showTabContextMenu(e, tab, group = "left") {
    e.preventDefault();
    e.stopPropagation();
    const list = getGroupTabs(group);
    const idx = list.findIndex((t) => t.path === tab.path);
    const isFile = tab.kind !== "package" && tab.kind !== "git";
    const dirty = isTabDirty(tab);

    const hasOtherClosable = list.some((t) => t.path !== tab.path && !t.pinned);
    const hasRightClosable = idx >= 0 && list.slice(idx + 1).some((t) => !t.pinned);
    const hasLeftClosable = idx > 0 && list.slice(0, idx).some((t) => !t.pinned);
    const hasSavedClosable = list.some((t) => !t.pinned && !isTabDirty(t));
    const canSwap = Boolean(
      state.splitOpen &&
      state.secondaryMode === "file" &&
      state.secondaryPath &&
      getActiveTab() &&
      getActiveTab().kind !== "package" &&
      getActiveTab().kind !== "git"
    );

    const canRunTab = isFile && isRunnableFilePath(tab.path);
    const isGleamTab = isFile && tab.path.toLowerCase().endsWith(".gleam");

    const menuItems = [
      {
        label: "▶ このファイルを実行 (Run)",
        disabled: !canRunTab,
        run: () => runFile(tab.path),
      },
      ...(isGleamTab
        ? [{ label: "🐞 このファイルをデバッグ実行", run: () => startDebugging(tab.path) }]
        : []),
      { sep: true },
      {
        label: "閉じる",
        kb: "Ctrl+W",
        run: () => (group === "right" ? closeRightTab(tab.path) : closeTab(tab.path)),
      },
      {
        label: "他を閉じる",
        disabled: !hasOtherClosable,
        run: () => closeOtherTabs(group, tab.path),
      },
      {
        label: "右のタブを閉じる",
        disabled: !hasRightClosable,
        run: () => closeTabsToRight(group, tab.path),
      },
      {
        label: "左のタブを閉じる",
        disabled: !hasLeftClosable,
        run: () => closeTabsToLeft(group, tab.path),
      },
      {
        label: "保存したものを閉じる",
        kb: "Ctrl+K U",
        disabled: !hasSavedClosable,
        run: () => closeSavedTabs(group),
      },
      {
        label: "すべて閉じる",
        kb: "Ctrl+K Ctrl+W",
        run: () => closeAllTabsInGroup(group),
      },
      { sep: true },
      {
        label: "閉じたタブを再度開く",
        kb: "Ctrl+Shift+T",
        disabled: state.closedTabsHistory.length === 0,
        run: () => reopenLastClosedTab(group),
      },
    ];

    if (isFile && dirty) {
      menuItems.push({
        label: "保存",
        kb: "Ctrl+S",
        run: async () => {
          if (group === "right") {
            state.secondaryPath = tab.path;
            await saveSpecificTab(tab);
          } else {
            await openFile(tab.path);
            await saveActiveFile();
          }
        },
      });
    }

    menuItems.push(
      {
        label: tab.pinned ? "📌 タブのピン留めを外す" : "📌 タブをピン留めする",
        run: () => togglePinTab(group, tab.path),
      },
      { sep: true },
      {
        label: "パスのコピー",
        kb: "Shift+Alt+C",
        disabled: !isFile,
        run: () => copySpecificFilePath(tab.path, false),
      },
      {
        label: "相対パスのコピー",
        kb: "Ctrl+K Ctrl+Shift+C",
        disabled: !isFile,
        run: () => copySpecificFilePath(tab.path, true),
      },
      {
        label: "エクスプローラーで表示",
        kb: "Shift+Alt+R",
        disabled: !isFile,
        run: () => revealInExplorer(tab.path),
      },
      {
        label: "サイドバーのツリーで選択",
        disabled: !isFile,
        run: () => revealFileInSidebarTree(tab.path),
      },
      { sep: true }
    );

    const isVert = state.splitOrientation === "vertical";
    if (group === "left") {
      menuItems.push(
        {
          label: "右側に分割して開く (左右2画面)",
          kb: "Ctrl+\\",
          disabled: !isFile,
          run: () => splitEditorInDirection("right", tab.path),
        },
        {
          label: "下側に分割して開く (上下2画面)",
          disabled: !isFile,
          run: () => splitEditorInDirection("down", tab.path),
        },
        {
          label: isVert ? "下側のエディターへ移動" : "右側のエディターへ移動",
          disabled: !isFile,
          run: () => moveTabToOtherSide(tab.path, "left"),
        }
      );
    } else {
      menuItems.push(
        {
          label: isVert ? "上側のエディターで開く" : "左側のエディターで開く",
          disabled: !isFile,
          run: () => openFile(tab.path),
        },
        {
          label: isVert ? "上側のエディターへ移動" : "左側のエディターへ移動",
          disabled: !isFile,
          run: () => moveTabToOtherSide(tab.path, "right"),
        }
      );
    }

    menuItems.push(
      {
        label: isVert ? "上下のエディターを入れ替える (上 ⇄ 下)" : "左右のエディターを入れ替える (左 ⇄ 右)",
        disabled: !canSwap,
        run: () => swapLeftAndRightEditors(),
      },
      {
        label: isVert ? "分割方向を左右分割に切り替える (◫)" : "分割方向を上下分割に切り替える (⊟)",
        kb: "Alt+Shift+0",
        disabled: !state.splitOpen,
        run: () => toggleSplitOrientation(),
      },
      {
        label: "このエディターグループを最大化 / 復元",
        kb: "Ctrl+K Ctrl+M",
        run: () => toggleMaximizeEditorArea(group),
      }
    );

    showVSCodeContextMenu(e.clientX, e.clientY, menuItems);
  }

  function showTabBarEmptyContextMenu(e, group = "left") {
    if (e.target.closest(".tab-item")) return;
    e.preventDefault();
    const list = getGroupTabs(group);
    const hasSaved = list.some((t) => !t.pinned && !isTabDirty(t));
    const isVert = state.splitOrientation === "vertical";
    showVSCodeContextMenu(e.clientX, e.clientY, [
      { label: "新しいテキスト ファイル", kb: "Ctrl+N", run: () => promptNewFile("src/") },
      {
        label: "閉じたタブを再度開く",
        kb: "Ctrl+Shift+T",
        disabled: state.closedTabsHistory.length === 0,
        run: () => reopenLastClosedTab(group),
      },
      { sep: true },
      {
        label: "保存したものを閉じる",
        kb: "Ctrl+K U",
        disabled: !hasSaved,
        run: () => closeSavedTabs(group),
      },
      {
        label: "すべて閉じる",
        kb: "Ctrl+K Ctrl+W",
        disabled: list.length === 0,
        run: () => closeAllTabsInGroup(group),
      },
      { sep: true },
      {
        label: "エディターを右に分割 (左右2画面)",
        kb: "Ctrl+\\",
        run: () => splitEditorInDirection("right"),
      },
      {
        label: "エディターを下に分割 (上下2画面)",
        run: () => splitEditorInDirection("down"),
      },
      {
        label: isVert ? "分割方向を左右分割に切替 (◫)" : "分割方向を上下分割に切替 (⊟)",
        kb: "Alt+Shift+0",
        disabled: !state.splitOpen,
        run: () => toggleSplitOrientation(),
      },
      {
        label: "分割比率を 50:50 に均等化",
        disabled: !state.splitOpen,
        run: () => resetSplitRatio(),
      },
      {
        label: "エディター表示領域を最大化 / 復元",
        kb: "Ctrl+K Ctrl+M",
        run: () => toggleMaximizeEditorArea(group),
      },
    ]);
  }

  function buildTabDomElement(tab, group, activePathInGroup) {
    const el = document.createElement("div");
    el.className = "tab-item"
      + (tab.path === activePathInGroup ? " active" : "")
      + (tab.pinned ? " pinned" : "");
    el.dataset.tabPath = tab.path;
    el.dataset.tabGroup = group;

    const isPkg = tab.kind === "package";
    const isGit = tab.kind === "git";
    const isFile = !isPkg && !isGit;
    const name = isPkg
      ? `Hex: ${tab.pkgName}`
      : isGit
      ? `Git: ${state.git?.repo?.name || state.config.name || "管理センター"}`
      : tab.path.split("/").pop();
    const dirty = isTabDirty(tab);

    if (tab.pinned) {
      const pinSpan = document.createElement("span");
      pinSpan.className = "tab-pin-icon";
      pinSpan.textContent = "📌";
      pinSpan.title = "ピン留め中 (クリックで解除)";
      pinSpan.onclick = (ev) => {
        ev.stopPropagation();
        togglePinTab(group, tab.path);
      };
      el.appendChild(pinSpan);
    }

    const ico = document.createElement("span");
    ico.textContent = isPkg ? "📦" : isGit ? "🌿" : fileIcon(name, false, false);
    if (isFile && name.endsWith(".gleam")) ico.style.color = "var(--gleam-star)";

    const lbl = document.createElement("span");
    lbl.textContent = name;
    lbl.title = isPkg
      ? `Hex Package: ${tab.pkgName}`
      : isGit
      ? "Git 管理センター & 変更履歴・コード差分"
      : `${tab.path} (${group === "right" ? "右側エディター" : "左側エディター"} — 右クリックでタブメニュー / ドラッグで移動)`;

    el.append(ico, lbl);
    if (dirty) {
      const dot = document.createElement("span");
      dot.className = "tab-dirty";
      dot.textContent = "●";
      el.appendChild(dot);
    }

    if (!tab.pinned) {
      const closeBtn = document.createElement("span");
      closeBtn.className = "tab-close";
      closeBtn.textContent = "✕";
      closeBtn.title = "閉じる (Ctrl+W)";
      closeBtn.onclick = (ev) => {
        ev.stopPropagation();
        if (group === "right") closeRightTab(tab.path);
        else closeTab(tab.path);
      };
      el.appendChild(closeBtn);
    }

    // Left click activates tab in its group
    el.onclick = () => {
      setFocusedEditorGroup(group);
      if (group === "right") {
        openInSecondarySplit(tab.path);
      } else {
        if (isPkg) openPackageDetail(tab.pkgName);
        else if (isGit) openGitCenter();
        else openFile(tab.path);
      }
    };

    // Middle click closes unpinned tab (VS Code standard!)
    el.addEventListener("auxclick", (ev) => {
      if (ev.button === 1 && !tab.pinned) {
        ev.preventDefault();
        ev.stopPropagation();
        if (group === "right") closeRightTab(tab.path);
        else closeTab(tab.path);
      }
    });

    // Right click opens authentic VS Code Tab Context Menu!
    el.addEventListener("contextmenu", (ev) => showTabContextMenu(ev, tab, group));

    // Drag & Drop (reorder within tab bar OR drag across Left <-> Right editor groups!)
    if (isFile) {
      el.draggable = true;
      el.addEventListener("dragstart", (ev) => {
        state.dragTabPayload = { source: group, path: tab.path };
        el.classList.add("dragging");
        if (ev.dataTransfer) {
          ev.dataTransfer.effectAllowed = "copyMove";
          ev.dataTransfer.setData("text/plain", tab.path);
        }
      });
      el.addEventListener("dragend", () => {
        el.classList.remove("dragging");
        state.dragTabPayload = null;
        clearTabDropIndicators();
        hideSplitDropOverlays();
      });
      el.addEventListener("dragover", (ev) => {
        if (!state.dragTabPayload) return;
        ev.preventDefault();
        clearTabDropIndicators();
        const rect = el.getBoundingClientRect();
        const after = ev.clientX > rect.left + rect.width / 2;
        el.classList.add(after ? "drop-after" : "drop-before");
      });
      el.addEventListener("dragleave", () => {
        el.classList.remove("drop-before", "drop-after");
      });
      el.addEventListener("drop", async (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const payload = state.dragTabPayload;
        const rect = el.getBoundingClientRect();
        const insertAfter = ev.clientX > rect.left + rect.width / 2;
        clearTabDropIndicators();
        hideSplitDropOverlays();
        if (!payload || !payload.path) return;
        await handleDropOnTabBar(payload, group, tab.path, insertAfter);
      });
    }

    return el;
  }

  function clearTabDropIndicators() {
    document.querySelectorAll(".tab-item.drop-before, .tab-item.drop-after").forEach((el) => {
      el.classList.remove("drop-before", "drop-after");
    });
  }

  async function handleDropOnTabBar(payload, targetGroup, targetTabPath = "", insertAfter = true) {
    const srcPath = payload.path;
    if (!srcPath || srcPath.startsWith("pkg:") || srcPath.startsWith("git:")) return;

    if (payload.source === targetGroup) {
      // Reorder tabs within the same group!
      const list = getGroupTabs(targetGroup);
      const fromIdx = list.findIndex((t) => t.path === srcPath);
      if (fromIdx < 0) return;
      const [moved] = list.splice(fromIdx, 1);
      if (!targetTabPath) {
        list.push(moved);
      } else {
        let toIdx = list.findIndex((t) => t.path === targetTabPath);
        if (toIdx < 0) list.push(moved);
        else {
          if (insertAfter) toIdx++;
          list.splice(toIdx, 0, moved);
        }
      }
      if (targetGroup === "right") renderSecondaryTabs();
      else renderTabs();
      return;
    }

    // Cross-group move (Left -> Right, Right -> Left, or Explorer Tree -> Left/Right)!
    if (targetGroup === "right") {
      await openInSecondarySplit(srcPath);
      if (payload.source === "left" && state.tabs.length > 1) {
        await closeTab(srcPath, true);
      }
      setFocusedEditorGroup("right");
    } else {
      await openFile(srcPath);
      if (payload.source === "right") {
        await closeRightTab(srcPath, true);
      }
      setFocusedEditorGroup("left");
    }
  }

  function revealActiveTabInStrip(bar) {
    if (!bar) return;
    requestAnimationFrame(() => {
      const activeEl = bar.querySelector(".tab-item.active");
      if (activeEl && bar.scrollWidth > bar.clientWidth) {
        activeEl.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
    });
  }

  function renderTabs() {
    const bar = $("tabsBar");
    if (!bar) return;
    bar.innerHTML = "";
    for (const tab of state.tabs) {
      bar.appendChild(buildTabDomElement(tab, "left", state.activePath));
    }
    revealActiveTabInStrip(bar);

    const isVert = state.splitOrientation === "vertical";
    const swapBtn = $("btnSwapLeftRight");
    if (swapBtn) {
      swapBtn.classList.toggle("hidden", !state.splitOpen);
      swapBtn.textContent = isVert ? "⇅ 上下入替" : "⇄ 左右入替";
      swapBtn.title = isVert
        ? "上側のファイルと下側のファイルを入れ替える (上 ⇄ 下)"
        : "左側のファイルと右側のファイルを入れ替える (左 ⇄ 右)";
    }
    const orientBtn = $("btnSplitOrientation");
    if (orientBtn) {
      orientBtn.classList.toggle("hidden", !state.splitOpen);
      orientBtn.textContent = isVert ? "◫ 左右分割へ" : "⊟ 上下分割へ";
    }
    const secOrientBtn = $("btnSecSplitOrientation");
    if (secOrientBtn) {
      secOrientBtn.textContent = isVert ? "◫" : "⊟";
      secOrientBtn.title = isVert
        ? "左右2画面分割へ切り替え (Alt+Shift+0)"
        : "上下2画面分割へ切り替え (Alt+Shift+0)";
    }
    const splitBtn = $("btnSplitEditor");
    if (splitBtn) {
      splitBtn.textContent = state.splitOpen
        ? (isVert ? "⊟ 分割解除" : "◫ 分割解除")
        : "◫ 2画面分割";
    }
    const maxBtn = $("btnMaximizeEditor");
    if (maxBtn) {
      const isMax = state.splitOpen ? state.maximizedGroup === "left" : state.editorAreaMaximized;
      maxBtn.classList.toggle("active", Boolean(isMax));
      maxBtn.textContent = isMax ? "⤡" : "⤢";
    }
    const secMaxBtn = $("btnMaximizeSecondaryGroup");
    if (secMaxBtn) {
      const isSecMax = state.maximizedGroup === "right";
      secMaxBtn.classList.toggle("active", isSecMax);
      secMaxBtn.textContent = isSecMax ? "⤡" : "⤢";
    }
    const syncBtn = $("btnSyncScrollToggle");
    if (syncBtn) {
      syncBtn.classList.toggle("active", Boolean(state.syncSplitScroll));
    }
    applyEditorsSplitLayout();
    syncNativeWindowTitle();
  }

  function renderSecondaryTabs() {
    const bar = $("secondaryTabsBar");
    if (!bar) return;
    bar.innerHTML = "";
    if (state.secondaryMode === "diff") {
      const pill = document.createElement("div");
      pill.className = "tab-item active";
      pill.innerHTML = `<span>⇄</span><span>${escapeHTML(state.secondaryDiffTitle || "差分プレビュー")}</span>`;
      bar.appendChild(pill);
      return;
    }
    if (state.secondaryMode === "json_tree") {
      const pill = document.createElement("div");
      pill.className = "tab-item active";
      pill.innerHTML = `<span>🌳</span><span>JSON 構造ツリー: ${escapeHTML(state.activePath)}</span>`;
      bar.appendChild(pill);
      return;
    }
    if (state.secondaryMode === "lang_map") {
      const pill = document.createElement("div");
      pill.className = "tab-item active";
      const ico = isErlangFilePath(state.activePath) ? "⚡" : "🟨";
      pill.innerHTML = `<span>${ico}</span><span>🧭 構造 &amp; Lint マップ: ${escapeHTML(state.activePath)}</span>`;
      bar.appendChild(pill);
      return;
    }
    for (const tab of state.rightTabs) {
      bar.appendChild(buildTabDomElement(tab, "right", state.secondaryPath));
    }
    revealActiveTabInStrip(bar);
  }

  function syncBufferAcrossGroups(path, newContent, markSaved = false) {
    for (const list of [state.tabs, state.rightTabs]) {
      const t = list.find((item) => item.path === path);
      if (t) {
        t.content = newContent;
        if (markSaved) t.savedContent = newContent;
      }
    }
  }

  async function saveSpecificTab(tab, opts = {}) {
    if (!tab || tab.kind === "package" || tab.kind === "git") return;
    if (tab.fileKind === "pdf" || tab.fileKind === "image" || tab.fileMeta?.truncated) {
      if (!opts.isAutoSave) toast("参照専用ビュー表示中です");
      return;
    }
    const isAutoSave = Boolean(opts.isAutoSave);
    const sentContent = tab.content;
    try {
      const res = await api("/api/files/write", {
        body: {
          path: tab.path,
          content: sentContent,
          ...(isAutoSave ? { formatOnSave: false } : {}),
        },
      });
      const userTypedDuringSave = tab.content !== sentContent;
      if (!userTypedDuringSave) {
        syncBufferAcrossGroups(tab.path, res.content, true);
        if (state.activePath === tab.path && isTabUsingCodeEditor(getActiveTab()) && res.content !== sentContent) {
          applyActiveBufferUpdate(res.content, { markSaved: true });
        }
        if (state.splitOpen && state.secondaryPath === tab.path && secTextarea && res.content !== sentContent) {
          secTextarea.value = res.content;
          renderSecondaryCodeLayer();
        }
      }
      if (res.config) state.config = res.config;
      if (res.tree) state.tree = res.tree;
      if (res.git) state.git = res.git;
      if (res.diagnostics) state.diagnostics = res.diagnostics;
      if (res.targetSummary) state.targetSummary = res.targetSummary;
      if (res.symbolsByModule) state.symbolsByModule = res.symbolsByModule;
      if (res.tests) state.tests = res.tests;
      if (res.preview) state.preview = res.preview;

      renderTargetModeUI();
      renderTabs();
      renderSecondaryTabs();
      renderFileTree();
      renderGitPanel();
      if (isJSErlangFilePath(tab.path) && !userTypedDuringSave) {
        runLangAnalyzeNow(tab.path, res.content, false);
      }
      renderEditorLayer();
      if (state.splitOpen) renderSecondaryCodeLayer();
      renderDiagnostics();
      if ($("panel-outline")?.classList.contains("active")) renderOutlineAndCompat();
      if ($("panel-testing")?.classList.contains("active")) renderTestsList();
      if (!$("inspectorPane")?.classList.contains("hidden")) renderCompiledInspector();
      renderStatusBar();
      if (!isAutoSave) toast(`保存しました: ${tab.path}`);
    } catch (err) {
      if (!isAutoSave) toast("保存失敗: " + err.message);
    }
  }

  async function saveActiveFile(opts = {}) {
    const isAutoSave = Boolean(opts && opts.isAutoSave);
    if (state.splitOpen && state.focusedEditorGroup === "right") {
      const rTab = getRightActiveTab();
      if (rTab) {
        await saveSpecificTab(rTab, { isAutoSave });
        return;
      }
    }
    const tab = getActiveTab();
    if (!tab || tab.kind === "package" || tab.kind === "git") return;

    // 1. Save Binary / Hex Byte Patches (.exe, .dll, .pdf in Hex mode, etc.)
    if (tab.fileKind === "binary" || tab.forceHex) {
      if (!tab.hexPatches || tab.hexPatches.size === 0) {
        toast("未保存のバイナリ変更はありません");
        return;
      }
      try {
        const patches = Array.from(tab.hexPatches.entries()).map(([offset, value]) => ({ offset, value }));
        const res = await api("/api/files/hex-patch", {
          body: { path: tab.path, patches },
        });
        tab.hexPatches.clear();
        tab.rawBust = Date.now();
        if (res.meta) {
          tab.fileMeta = {
            ...tab.fileMeta,
            size: res.meta.size || tab.fileMeta.size,
            sha256: res.meta.sha256 || tab.fileMeta.sha256,
            pe: res.meta.pe || tab.fileMeta.pe,
            pdfPages: res.meta.pdfPages || tab.fileMeta.pdfPages,
          };
          if (typeof res.meta.content === "string" && tab.fileKind !== "binary" && tab.fileKind !== "pdf" && tab.fileKind !== "image") {
            tab.content = res.meta.content;
            tab.savedContent = res.meta.content;
          }
        }
        await loadHexPage(tab, tab.hexOffset || 0, true);
        renderTabs();
        refreshFileTree();
        toast(`バイナリ変更 (${patches.length} バイト) を保存しました: ${tab.path}`);
      } catch (err) {
        toast("バイナリ保存エラー: " + err.message);
      }
      return;
    }

    // 2. Read-only reference modes (PDF / Image) or 1MB+ truncated guard
    if (tab.fileKind === "pdf" || tab.fileKind === "image") {
      toast("参照ビュー表示中です（バイト編集を行う場合は「🔢 Hex 編集」へ切り替えてください）");
      return;
    }
    if (tab.fileMeta?.truncated) {
      toast("1MB超の保護プレビュー中のためテキスト上書きを防止しています（Hex エディタで編集可能）");
      return;
    }

    // 3. Save Text / Gleam / CSV / JSON
    const sentContent = tab.content;
    try {
      const res = await api("/api/files/write", {
        body: {
          path: tab.path,
          content: sentContent,
          ...(isAutoSave ? { formatOnSave: false } : {}),
        },
      });
      const usesCode = isTabUsingCodeEditor(tab);
      const userTypedDuringSave = tab.content !== sentContent;
      if (!userTypedDuringSave) {
        const selLoc = usesCode ? getCursorLineCol() : { line: 1, col: 1 };
        syncBufferAcrossGroups(tab.path, res.content, true);
        if (usesCode && res.content !== sentContent) {
          applyActiveBufferUpdate(res.content, { markSaved: true, preserveLineCol: selLoc });
        }
        if (state.splitOpen && state.secondaryPath === tab.path && secTextarea && res.content !== sentContent) {
          secTextarea.value = res.content;
          renderSecondaryCodeLayer();
        }
      }
      if (res.config) state.config = res.config;
      if (res.tree) state.tree = res.tree;
      if (res.git) state.git = res.git;
      if (res.diagnostics) state.diagnostics = res.diagnostics;
      if (res.targetSummary) state.targetSummary = res.targetSummary;
      if (res.symbolsByModule) state.symbolsByModule = res.symbolsByModule;
      if (res.tests) state.tests = res.tests;
      if (res.preview) state.preview = res.preview;

      if (!userTypedDuringSave) {
        if (tab.fileKind === "json") {
          updateJSONValidationForTab(tab);
        } else if (tab.fileKind === "csv") {
          renderFileModeBar(tab);
        } else if (isJSErlangFilePath(tab.path)) {
          runLangAnalyzeNow(tab.path, res.content, false);
        }
      }

      renderTargetModeUI();
      renderTabs();
      renderFileTree();
      renderGitPanel();
      if (usesCode) renderEditorLayer();
      renderDiagnostics();
      if ($("panel-outline")?.classList.contains("active")) renderOutlineAndCompat();
      if ($("panel-testing")?.classList.contains("active")) renderTestsList();
      if (!$("inspectorPane")?.classList.contains("hidden")) renderCompiledInspector();
      renderStatusBar();

      if (!isAutoSave) {
        if (tab.fileKind === "json" && tab.jsonStatus && !tab.jsonStatus.valid) {
          toast(`保存しました (${tab.path}) — ⚠ JSON 構文エラーが残っています`);
        } else {
          toast(`保存しました: ${tab.path}`);
        }
      }
    } catch (err) {
      if (!isAutoSave) toast("保存失敗: " + err.message);
    }
  }

  async function saveAllFiles() {
    const seenPaths = new Set();
    for (const tab of [...state.tabs, ...state.rightTabs]) {
      if (!tab || seenPaths.has(tab.path) || !isTabDirty(tab)) continue;
      seenPaths.add(tab.path);
      if (tab.fileKind === "binary" || tab.forceHex) {
        const patches = Array.from(tab.hexPatches.entries()).map(([offset, value]) => ({ offset, value }));
        await api("/api/files/hex-patch", { body: { path: tab.path, patches } });
        tab.hexPatches.clear();
      } else if (!tab.fileMeta?.truncated) {
        const res = await api("/api/files/write", { body: { path: tab.path, content: tab.content } });
        syncBufferAcrossGroups(tab.path, res.content, true);
      }
    }
    const cur = getActiveTab();
    if (cur && (cur.fileKind === "binary" || cur.forceHex)) {
      await loadHexPage(cur, cur.hexOffset || 0, true);
    }
    renderTabs();
    renderSecondaryTabs();
    triggerLiveAnalyze();
    toast("すべてのファイルを保存しました");
  }

  // ==================== SYNTAX HIGHLIGHTING, GUTTER, SQUIGGLES & MINIMAP ====================
  const GLEAM_KEYWORDS = new Set([
    "as", "assert", "auto", "case", "const", "delegate", "derive", "echo", "else",
    "fn", "if", "implement", "import", "let", "macro", "opaque", "panic", "pub",
    "test", "todo", "type", "use",
  ]);

  function escapeHTML(str) {
    return str
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }

  const HL_CACHE = new Map();
  const HL_CACHE_MAX = 4500;

  function highlightLine(line, ext) {
    // Performance guard: never stall regex/char tokenizers on ultra-long minified single lines
    if (line.length > 2200) return escapeHTML(line);
    const cacheKey = ext + "\n" + line;
    const cached = HL_CACHE.get(cacheKey);
    if (cached !== undefined) return cached;

    let res;
    if (ext === ".json" || ext === ".webmanifest") res = highlightJSONLine(line);
    else if (ext === ".csv") res = highlightCSVLine(line, ",");
    else if (ext === ".tsv") res = highlightCSVLine(line, "\t");
    else if (ext === ".toml") res = highlightTomlLine(line);
    else if (ext === ".erl" || ext === ".hrl" || ext === ".app") res = highlightErlangLine(line);
    else if (ext === ".mjs" || ext === ".js" || ext === ".cjs" || ext === ".jsx" || ext === ".ts" || ext === ".tsx") res = highlightJSLine(line);
    else res = highlightGleamLine(line);

    if (HL_CACHE.size >= HL_CACHE_MAX) {
      HL_CACHE.clear();
    }
    HL_CACHE.set(cacheKey, res);
    return res;
  }

  function highlightCSVLine(line, sep = ",") {
    if (!line) return "";
    let out = "";
    let colIdx = 0;
    let fieldBuf = "";
    let inQuotes = false;
    for (let i = 0; i < line.length; i++) {
      const ch = line[i];
      if (ch === '"') {
        if (inQuotes && line[i + 1] === '"') {
          fieldBuf += '""';
          i++;
          continue;
        }
        inQuotes = !inQuotes;
        fieldBuf += ch;
        continue;
      }
      if (!inQuotes && ch === sep) {
        out += `<span class="csv-c${colIdx % 8}">${escapeHTML(fieldBuf)}</span><span class="csv-sep">${escapeHTML(sep)}</span>`;
        fieldBuf = "";
        colIdx++;
        continue;
      }
      fieldBuf += ch;
    }
    out += `<span class="csv-c${colIdx % 8}">${escapeHTML(fieldBuf)}</span>`;
    return out;
  }

  function highlightJSONLine(line) {
    let out = "";
    let i = 0;
    const n = line.length;
    while (i < n) {
      const ch = line[i];
      // Illegal comments in JSON -> highlight unmistakably in red
      if (ch === "/" && (line[i + 1] === "/" || line[i + 1] === "*")) {
        out += `<span class="tok-json-err">${escapeHTML(line.slice(i))}</span>`;
        break;
      }
      // Illegal single-quoted strings in JSON -> highlight in red
      if (ch === "'") {
        let j = i + 1;
        while (j < n) {
          if (line[j] === "\\") { j += 2; continue; }
          if (line[j] === "'") { j++; break; }
          j++;
        }
        out += `<span class="tok-json-err">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      // Double-quoted JSON strings (distinguish object keys vs string values!)
      if (ch === '"') {
        let j = i + 1;
        let closed = false;
        while (j < n) {
          if (line[j] === "\\") { j += 2; continue; }
          if (line[j] === '"') { j++; closed = true; break; }
          j++;
        }
        let k = j;
        while (k < n && (line[k] === " " || line[k] === "\t")) k++;
        const isKey = closed && line[k] === ":";
        const cls = !closed ? "tok-json-err" : isKey ? "tok-lbl" : "tok-str";
        out += `<span class="${cls}">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      // Numbers
      if (ch === "-" || (ch >= "0" && ch <= "9")) {
        let j = i + 1;
        while (j < n && /[0-9.eE+-]/.test(line[j])) j++;
        const numTok = line.slice(i, j);
        const validNum = /^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$/.test(numTok);
        out += `<span class="${validNum ? "tok-num" : "tok-json-err"}">${escapeHTML(numTok)}</span>`;
        i = j;
        continue;
      }
      // Literals (true, false, null) vs illegal identifiers (undefined, NaN, unquoted keys)
      if (/[a-zA-Z_$]/.test(ch)) {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_$]/.test(line[j])) j++;
        const word = line.slice(i, j);
        if (word === "true" || word === "false" || word === "null") {
          out += `<span class="tok-kw">${word}</span>`;
        } else {
          out += `<span class="tok-json-err">${escapeHTML(word)}</span>`;
        }
        i = j;
        continue;
      }
      out += escapeHTML(ch);
      i++;
    }
    return out;
  }

  function highlightGleamLine(line) {
    let out = "";
    let i = 0;
    const n = line.length;
    while (i < n) {
      // Comments
      if (line[i] === "/" && line[i + 1] === "/") {
        const cls = line[i + 2] === "/" ? "tok-doc" : "tok-comment";
        out += `<span class="${cls}">${escapeHTML(line.slice(i))}</span>`;
        break;
      }
      // Attributes @external, @target, @deprecated
      if (line[i] === "@") {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_]/.test(line[j])) j++;
        out += `<span class="tok-attr">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      // Strings
      if (line[i] === '"') {
        let j = i + 1;
        while (j < n) {
          if (line[j] === "\\") { j += 2; continue; }
          if (line[j] === '"') { j++; break; }
          j++;
        }
        out += `<span class="tok-str">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      // Numbers
      if (/[0-9]/.test(line[i]) && (i === 0 || !/[a-zA-Z0-9_]/.test(line[i - 1]))) {
        let j = i;
        while (j < n && /[0-9a-fA-FxXoObB_.]/.test(line[j])) j++;
        out += `<span class="tok-num">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      // Multi-char Gleam operators
      const two = line.slice(i, i + 2);
      if (["|>", "->", "<-", "<>", "==", "!=", "<=", ">=", "&&", "||", "+.", "-.", "*.", "/.", "<<", ">>", ".."].includes(two)) {
        out += `<span class="tok-op">${escapeHTML(two)}</span>`;
        i += 2;
        continue;
      }
      // Identifiers / Types / Keywords / Labels
      if (/[a-zA-Z_]/.test(line[i])) {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_]/.test(line[j])) j++;
        const word = line.slice(i, j);
        if (GLEAM_KEYWORDS.has(word)) {
          out += `<span class="tok-kw">${word}</span>`;
        } else if (/^[A-Z]/.test(word)) {
          out += `<span class="tok-type">${word}</span>`;
        } else if (line[j] === ":") {
          out += `<span class="tok-lbl">${word}</span>`;
        } else if (line[j] === "(") {
          out += `<span class="tok-fn">${word}</span>`;
        } else if (word.startsWith("_")) {
          out += `<span class="tok-comment">${word}</span>`;
        } else {
          out += escapeHTML(word);
        }
        i = j;
        continue;
      }
      out += escapeHTML(line[i]);
      i++;
    }
    return out;
  }

  function highlightTomlLine(line) {
    const trimmed = line.trim();
    if (trimmed.startsWith("#")) return `<span class="tok-comment">${escapeHTML(line)}</span>`;
    if (trimmed.startsWith("[") && trimmed.endsWith("]")) return `<span class="tok-kw">${escapeHTML(line)}</span>`;
    const eq = line.indexOf("=");
    if (eq > 0) {
      return `<span class="tok-lbl">${escapeHTML(line.slice(0, eq))}</span>=<span class="tok-str">${escapeHTML(line.slice(eq + 1))}</span>`;
    }
    return escapeHTML(line);
  }

  const ERLANG_KEYWORDS = new Set([
    "after", "and", "andalso", "band", "begin", "bnot", "bor", "bsl", "bsr", "bxor",
    "case", "catch", "cond", "div", "else", "end", "fun", "if", "let", "maybe",
    "not", "of", "or", "orelse", "query", "receive", "rem", "try", "when", "xor",
  ]);

  const ERLANG_WELL_KNOWN_ATOMS = new Set([
    "true", "false", "ok", "error", "undefined", "nil", "infinity", "normal",
    "shutdown", "brutal_kill", "trap_exit", "noreply", "reply", "stop", "ignore",
    "badarg", "badmatch", "undef", "timeout", "none",
  ]);

  const ERLANG_BIT_SPECS = new Set([
    "integer", "float", "binary", "bytes", "bitstring", "bits", "utf8", "utf16", "utf32",
    "signed", "unsigned", "big", "little", "native", "unit",
  ]);

  const JS_KEYWORDS = new Set([
    "as", "async", "await", "break", "case", "catch", "class", "const", "continue",
    "debugger", "declare", "default", "delete", "do", "else", "enum", "export",
    "extends", "finally", "for", "from", "function", "get", "if", "implements",
    "import", "in", "infer", "instanceof", "interface", "keyof", "let", "namespace",
    "new", "of", "private", "protected", "public", "readonly", "return", "satisfies",
    "set", "static", "super", "switch", "this", "throw", "try", "type", "typeof",
    "var", "void", "while", "with", "yield",
  ]);

  const JS_LITERALS = new Set([
    "true", "false", "null", "undefined", "NaN", "Infinity", "globalThis",
  ]);

  const JS_BUILTINS = new Set([
    "Array", "ArrayBuffer", "BigInt", "Boolean", "Buffer", "DataView", "Date",
    "Error", "Intl", "JSON", "Map", "Math", "Number", "Object", "Promise", "Proxy",
    "RangeError", "Reflect", "RegExp", "Set", "String", "Symbol", "SyntaxError",
    "TextDecoder", "TextEncoder", "TypeError", "URL", "URLSearchParams", "Uint8Array",
    "WeakMap", "WeakSet", "clearInterval", "clearTimeout", "console", "fetch",
    "process", "queueMicrotask", "setInterval", "setTimeout", "structuredClone",
  ]);

  const JS_REGEX_PRECEDERS = new Set([
    "await", "case", "delete", "else", "in", "instanceof", "new", "of",
    "return", "throw", "typeof", "void", "yield",
  ]);

  function highlightErlangLine(line) {
    let out = "";
    let i = 0;
    const n = line.length;
    let onlyLeadingWS = true;

    while (i < n) {
      const ch = line[i];
      if (ch === " " || ch === "\t") {
        out += ch;
        i++;
        continue;
      }

      // 1. Comments (% and %% doc comments — never triggered inside strings or quoted atoms)
      if (ch === "%") {
        const cls = line[i + 1] === "%" ? "tok-doc" : "tok-comment";
        out += `<span class="${cls}">${escapeHTML(line.slice(i))}</span>`;
        break;
      }

      // 2. Module attributes at line start (-module, -export, -spec, -record, -define, -behaviour, etc.)
      if (onlyLeadingWS && ch === "-" && /[a-z_]/.test(line[i + 1] || "")) {
        onlyLeadingWS = false;
        let j = i + 2;
        while (j < n && /[a-zA-Z0-9_]/.test(line[j])) j++;
        out += `<span class="tok-op">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }
      onlyLeadingWS = false;

      // 3. Double-quoted string "..."
      if (ch === '"') {
        let j = i + 1;
        while (j < n) {
          if (line[j] === "\\") { j = Math.min(n, j + 2); continue; }
          if (line[j] === '"') { j++; break; }
          j++;
        }
        out += `<span class="tok-str">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 4. Single-quoted atom '...'
      if (ch === "'") {
        let j = i + 1;
        while (j < n) {
          if (line[j] === "\\") { j = Math.min(n, j + 2); continue; }
          if (line[j] === "'") { j++; break; }
          j++;
        }
        let cls = "tok-atom";
        if (line[j] === ":" && line[j + 1] !== ":" && line[j + 1] !== "=") cls = "tok-mod";
        else if (line[j] === "(" || (line[j] === "/" && /[0-9]/.test(line[j + 1] || ""))) cls = "tok-fn";
        out += `<span class="${cls}">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 5. Character literals ($a, $\n, $\x{1F600})
      if (ch === "$" && i + 1 < n) {
        let j = i + 2;
        if (line[i + 1] === "\\" && j < n) {
          if (line[j] === "x" && line[j + 1] === "{") {
            while (j < n && line[j] !== "}") j++;
            if (j < n) j++;
          } else {
            j++;
          }
        }
        out += `<span class="tok-str">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 6. Macros (?MODULE, ?LINE, ?TIMEOUT) & Records (#state, #user)
      if ((ch === "?" && /[a-zA-Z_]/.test(line[i + 1] || "")) || (ch === "#" && /[a-z_]/.test(line[i + 1] || ""))) {
        let j = i + 2;
        while (j < n && /[a-zA-Z0-9_@]/.test(line[j])) j++;
        out += `<span class="tok-macro">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 7. Numbers (integers, floats, radix literals 16#FF, 2#1010)
      if (ch >= "0" && ch <= "9" && (i === 0 || !/[a-zA-Z0-9_@]/.test(line[i - 1]))) {
        let j = i + 1;
        while (j < n && /[0-9_]/.test(line[j])) j++;
        if (line[j] === "#" && /[0-9a-zA-Z]/.test(line[j + 1] || "")) {
          j++;
          while (j < n && /[0-9a-zA-Z_]/.test(line[j])) j++;
        } else if (line[j] === "." && /[0-9]/.test(line[j + 1] || "")) {
          j++;
          while (j < n && /[0-9_]/.test(line[j])) j++;
          if ((line[j] === "e" || line[j] === "E") && /[0-9+-]/.test(line[j + 1] || "")) {
            j++;
            if (line[j] === "+" || line[j] === "-") j++;
            while (j < n && /[0-9_]/.test(line[j])) j++;
          }
        }
        out += `<span class="tok-num">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 8. Multi-character & message-passing operators
      const three = line.slice(i, i + 3);
      if (three === "=:=" || three === "=/=") {
        out += `<span class="tok-op">${escapeHTML(three)}</span>`;
        i += 3;
        continue;
      }
      const two = line.slice(i, i + 2);
      if (["<<", ">>", "->", "<-", "<=", "=>", ":=", "||", "++", "--", "/=", "=<", ">=", "==", "::", ".."].includes(two)) {
        out += `<span class="tok-op">${escapeHTML(two)}</span>`;
        i += 2;
        continue;
      }
      if (ch === "!") {
        out += `<span class="tok-op">!</span>`;
        i++;
        continue;
      }

      // 9. Bitstring type specifiers (/utf8, /binary, /integer, /unsigned)
      if (ch === "/" && /[a-z]/.test(line[i + 1] || "")) {
        let j = i + 1;
        while (j < n && /[a-z0-9_]/.test(line[j])) j++;
        const specWord = line.slice(i + 1, j);
        if (ERLANG_BIT_SPECS.has(specWord)) {
          out += `<span class="tok-interp">${escapeHTML(line.slice(i, j))}</span>`;
          i = j;
          continue;
        }
      }

      // 10. Variables, Keywords, Module:Fun calls, Functions, Atoms
      if (/[a-zA-Z_]/.test(ch)) {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_@]/.test(line[j])) j++;
        const word = line.slice(i, j);
        if (word.startsWith("_")) {
          out += `<span class="tok-comment">${escapeHTML(word)}</span>`;
        } else if (ch >= "A" && ch <= "Z") {
          out += `<span class="tok-var">${escapeHTML(word)}</span>`;
        } else if (ERLANG_KEYWORDS.has(word)) {
          out += `<span class="tok-kw">${word}</span>`;
        } else if (line[j] === ":" && line[j + 1] !== ":" && line[j + 1] !== "=") {
          out += `<span class="tok-mod">${escapeHTML(word)}</span>`;
        } else if (line[j] === "(" || (line[j] === "/" && /[0-9]/.test(line[j + 1] || ""))) {
          out += `<span class="tok-fn">${escapeHTML(word)}</span>`;
        } else if (ERLANG_WELL_KNOWN_ATOMS.has(word)) {
          out += `<span class="tok-atom">${escapeHTML(word)}</span>`;
        } else {
          out += escapeHTML(word);
        }
        i = j;
        continue;
      }

      out += escapeHTML(ch);
      i++;
    }
    return out;
  }

  function highlightJSSegment(seg) {
    let out = "";
    let i = 0;
    const n = seg.length;
    let prevNonWS = "";
    let prevWord = "";

    while (i < n) {
      const ch = seg[i];
      if (ch === " " || ch === "\t") {
        out += ch;
        i++;
        continue;
      }

      // 1. Line comment // or ///
      if (ch === "/" && seg[i + 1] === "/") {
        const cls = seg[i + 2] === "/" ? "tok-doc" : "tok-comment";
        out += `<span class="${cls}">${escapeHTML(seg.slice(i))}</span>`;
        break;
      }

      // 2. Block / JSDoc comment /* ... */
      if (ch === "/" && seg[i + 1] === "*") {
        const endIdx = seg.indexOf("*/", i + 2);
        const j = endIdx >= 0 ? endIdx + 2 : n;
        const cls = seg[i + 2] === "*" ? "tok-doc" : "tok-comment";
        out += `<span class="${cls}">${escapeHTML(seg.slice(i, j))}</span>`;
        i = j;
        continue;
      }

      // 3. Double or single quoted string
      if (ch === '"' || ch === "'") {
        let j = i + 1;
        while (j < n) {
          if (seg[j] === "\\") { j = Math.min(n, j + 2); continue; }
          if (seg[j] === ch) { j++; break; }
          j++;
        }
        out += `<span class="tok-str">${escapeHTML(seg.slice(i, j))}</span>`;
        prevNonWS = ch;
        prevWord = "";
        i = j;
        continue;
      }

      // 4. Template literal `...${expr}...` with highlighted interpolation
      if (ch === "`") {
        out += '<span class="tok-str">`</span>';
        i++;
        let litStart = i;
        while (i < n) {
          if (seg[i] === "\\") {
            i = Math.min(n, i + 2);
            continue;
          }
          if (seg[i] === "`") {
            if (i > litStart) {
              out += `<span class="tok-str">${escapeHTML(seg.slice(litStart, i))}</span>`;
            }
            out += '<span class="tok-str">`</span>';
            i++;
            litStart = i;
            break;
          }
          if (seg[i] === "$" && seg[i + 1] === "{") {
            if (i > litStart) {
              out += `<span class="tok-str">${escapeHTML(seg.slice(litStart, i))}</span>`;
            }
            out += '<span class="tok-interp">${</span>';
            i += 2;
            const exprStart = i;
            let depth = 1;
            while (i < n && depth > 0) {
              const c2 = seg[i];
              if (c2 === '"' || c2 === "'") {
                i++;
                while (i < n) {
                  if (seg[i] === "\\") { i = Math.min(n, i + 2); continue; }
                  if (seg[i] === c2) { i++; break; }
                  i++;
                }
                continue;
              }
              if (c2 === "{") { depth++; i++; continue; }
              if (c2 === "}") {
                depth--;
                if (depth === 0) break;
                i++;
                continue;
              }
              i++;
            }
            out += highlightJSSegment(seg.slice(exprStart, i));
            if (i < n && seg[i] === "}") {
              out += '<span class="tok-interp">}</span>';
              i++;
            }
            litStart = i;
            continue;
          }
          i++;
        }
        if (i > litStart) {
          out += `<span class="tok-str">${escapeHTML(seg.slice(litStart, i))}</span>`;
        }
        prevNonWS = "`";
        prevWord = "";
        continue;
      }

      // 5. Regular expression literal /pattern/flags
      if (ch === "/" && seg[i + 1] && !"/* =".includes(seg[i + 1])) {
        const canRegex = prevNonWS === "" || "([{:;,=!?&|+~^%<>-".includes(prevNonWS) || JS_REGEX_PRECEDERS.has(prevWord);
        if (canRegex) {
          let j = i + 1;
          let inClass = false;
          let closed = false;
          while (j < n) {
            if (seg[j] === "\\") { j = Math.min(n, j + 2); continue; }
            if (seg[j] === "[") { inClass = true; j++; continue; }
            if (seg[j] === "]") { inClass = false; j++; continue; }
            if (seg[j] === "/" && !inClass) { closed = true; j++; break; }
            j++;
          }
          if (closed) {
            while (j < n && /[dgimsuvy]/.test(seg[j])) j++;
            out += `<span class="tok-regex">${escapeHTML(seg.slice(i, j))}</span>`;
            prevNonWS = "/";
            prevWord = "";
            i = j;
            continue;
          }
        }
      }

      // 6. Decorators @decorator
      if (ch === "@" && /[a-zA-Z_$]/.test(seg[i + 1] || "")) {
        let j = i + 2;
        while (j < n && /[a-zA-Z0-9_$.]/.test(seg[j])) j++;
        out += `<span class="tok-macro">${escapeHTML(seg.slice(i, j))}</span>`;
        prevNonWS = "@";
        prevWord = "";
        i = j;
        continue;
      }

      // 7. Numeric literals (hex, binary, octal, floats, BigInt 100n)
      if (ch >= "0" && ch <= "9" && (i === 0 || !/[a-zA-Z0-9_$]/.test(seg[i - 1]))) {
        let j = i + 1;
        while (j < n && /[0-9a-fA-FxXoObB_.]/.test(seg[j])) j++;
        if ((seg[j - 1] === "e" || seg[j - 1] === "E") && (seg[j] === "+" || seg[j] === "-")) {
          j++;
          while (j < n && /[0-9_]/.test(seg[j])) j++;
        }
        if (seg[j] === "n" && !/[a-zA-Z0-9_$]/.test(seg[j + 1] || "")) j++;
        out += `<span class="tok-num">${escapeHTML(seg.slice(i, j))}</span>`;
        prevNonWS = "0";
        prevWord = "";
        i = j;
        continue;
      }

      // 8. Multi-character JS/TS operators
      const three = seg.slice(i, i + 3);
      if (["===", "!==", ">>>", "...", "??=", "||=", "&&=", "**="].includes(three)) {
        out += `<span class="tok-op">${escapeHTML(three)}</span>`;
        prevNonWS = three[2];
        prevWord = "";
        i += 3;
        continue;
      }
      const two = seg.slice(i, i + 2);
      if (["=>", "?.","??", "<=", ">=", "==", "!=", "&&", "||", "**", "++", "--", "<<", ">>", "+=", "-=", "*=", "/=", "%="].includes(two)) {
        out += `<span class="tok-op">${escapeHTML(two)}</span>`;
        prevNonWS = two[1];
        prevWord = "";
        i += 2;
        continue;
      }

      // 9. Identifiers, Keywords, Built-ins, Classes/Types, Function calls, Object keys
      if (/[a-zA-Z_$]/.test(ch)) {
        let j = i + 1;
        while (j < n && /[a-zA-Z0-9_$]/.test(seg[j])) j++;
        const word = seg.slice(i, j);
        let k = j;
        while (k < n && (seg[k] === " " || seg[k] === "\t")) k++;
        const nextCh = seg[k] || "";

        if (prevNonWS !== "." && JS_KEYWORDS.has(word)) {
          out += `<span class="tok-kw">${word}</span>`;
        } else if (prevNonWS !== "." && JS_LITERALS.has(word)) {
          out += `<span class="tok-atom">${word}</span>`;
        } else if (prevNonWS !== "." && JS_BUILTINS.has(word)) {
          out += `<span class="tok-mod">${word}</span>`;
        } else if (ch >= "A" && ch <= "Z") {
          out += `<span class="tok-type">${escapeHTML(word)}</span>`;
        } else if (nextCh === "(") {
          out += `<span class="tok-fn">${escapeHTML(word)}</span>`;
        } else if (seg[j] === ":" && seg[j + 1] !== ":" && prevNonWS !== "?") {
          out += `<span class="tok-lbl">${escapeHTML(word)}</span>`;
        } else if (prevNonWS === ".") {
          out += `<span class="tok-var">${escapeHTML(word)}</span>`;
        } else {
          out += escapeHTML(word);
        }
        prevNonWS = word[word.length - 1];
        prevWord = word;
        i = j;
        continue;
      }

      prevNonWS = ch;
      prevWord = "";
      out += escapeHTML(ch);
      i++;
    }
    return out;
  }

  function highlightJSLine(line) {
    // JSDoc continuation lines: ` * @param {string} x`
    if (/^\s*\*(?:\s|$)/.test(line)) {
      let out = "";
      let i = 0;
      const n = line.length;
      while (i < n) {
        if (line[i] === "@" && /[a-zA-Z]/.test(line[i + 1] || "")) {
          let j = i + 2;
          while (j < n && /[a-zA-Z0-9_]/.test(line[j])) j++;
          out += `<span class="tok-attr">${escapeHTML(line.slice(i, j))}</span>`;
          i = j;
          continue;
        }
        if (line[i] === "{") {
          const closeIdx = line.indexOf("}", i + 1);
          if (closeIdx > i) {
            out += `<span class="tok-type">${escapeHTML(line.slice(i, closeIdx + 1))}</span>`;
            i = closeIdx + 1;
            continue;
          }
        }
        let j = i + 1;
        while (j < n && line[j] !== "@" && line[j] !== "{") j++;
        out += `<span class="tok-doc">${escapeHTML(line.slice(i, j))}</span>`;
        i = j;
      }
      return out;
    }
    return highlightJSSegment(line);
  }

  function currentFileExt(path) {
    if (!path) return ".gleam";
    const lower = path.toLowerCase();
    if (lower.endsWith(".d.ts")) return ".ts";
    if (lower.endsWith(".app.src")) return ".app";
    const dot = lower.lastIndexOf(".");
    return dot >= 0 ? lower.slice(dot) : "";
  }

  function getCursorLineCol() {
    const val = textarea.value;
    const pos = textarea.selectionStart || 0;
    const before = val.slice(0, pos);
    const lines = before.split("\n");
    return {
      line: lines.length,
      col: lines[lines.length - 1].length + 1,
    };
  }

  function syncEditorScroll() {
    const maxTop = Math.max(0, textarea.scrollHeight - textarea.clientHeight);
    if (textarea.scrollTop > maxTop) {
      textarea.scrollTop = maxTop;
    }
    const st = textarea.scrollTop;
    const sl = textarea.scrollLeft;
    const tx = `translate3d(${-sl}px, ${-st}px, 0)`;
    highlightContent.style.transform = tx;
    if (findOverlay) findOverlay.style.transform = tx;
    gutterContent.style.transform = `translate3d(0, ${-st}px, 0)`;
    const cur = getActiveTab();
    if (cur) {
      cur.scrollTop = st;
      cur.scrollLeft = sl;
    }
    if (
      state.syncSplitScroll &&
      state.splitOpen &&
      state.secondaryMode === "file" &&
      secTextarea &&
      !syncScrollLock &&
      !$("secondaryCodePane")?.classList.contains("hidden")
    ) {
      syncScrollLock = true;
      const ratio = maxTop > 0 ? st / maxTop : 0;
      const secMaxTop = Math.max(0, secTextarea.scrollHeight - secTextarea.clientHeight);
      secTextarea.scrollTop = Math.round(ratio * secMaxTop);
      secTextarea.scrollLeft = sl;
      syncSecondaryEditorScroll();
      syncScrollLock = false;
    }
    if (!scrollRafPending) {
      scrollRafPending = true;
      requestAnimationFrame(() => {
        scrollRafPending = false;
        drawMinimapViewport();
      });
    }
  }

  function applyActiveBufferUpdate(newContent, opts = {}) {
    const tab = getActiveTab();
    const prevLoc = opts.preserveLineCol || getCursorLineCol();
    const prevScrollTop = textarea.scrollTop;
    const prevScrollLeft = textarea.scrollLeft;

    if (tab) {
      tab.content = newContent;
      if (opts.markSaved) {
        tab.savedContent = newContent;
      }
    }
    textarea.value = newContent;

    // Restore cursor cleanly to valid line/column within updated buffer
    const newLines = newContent.split("\n");
    const targetLine = Math.max(1, Math.min(prevLoc.line, newLines.length));
    let offset = 0;
    for (let i = 0; i < targetLine - 1; i++) {
      offset += newLines[i].length + 1;
    }
    offset += Math.max(0, Math.min(prevLoc.col - 1, newLines[targetLine - 1].length));
    textarea.setSelectionRange(offset, offset);

    renderTabs();
    updateCursorStatus();
    renderEditorLayer();
    if (findState.open && (findState.group === "left" || state.secondaryPath === state.activePath)) {
      recomputeFindMatches({ pickMode: "keepNearest", reveal: false });
    }

    const maxTop = Math.max(0, textarea.scrollHeight - textarea.clientHeight);
    textarea.scrollTop = Math.min(prevScrollTop, maxTop);
    textarea.scrollLeft = prevScrollLeft;
    syncEditorScroll();
    requestAnimationFrame(() => {
      const rafMaxTop = Math.max(0, textarea.scrollHeight - textarea.clientHeight);
      if (textarea.scrollTop > rafMaxTop) textarea.scrollTop = rafMaxTop;
      syncEditorScroll();
    });
    if (state.splitOpen) renderSecondarySplit();
  }

  // Delegated O(1) Gutter Click Listeners (zero per-line closure allocations!)
  gutterContent.addEventListener("click", (e) => {
    const row = e.target.closest(".gutter-line");
    if (!row || !state.activePath) return;
    const ln = parseInt(row.dataset.ln, 10);
    if (ln > 0) toggleBreakpoint(state.activePath, ln);
  });
  if (secGutterContent) {
    secGutterContent.addEventListener("click", (e) => {
      const row = e.target.closest(".gutter-line");
      if (!row || !state.secondaryPath) return;
      const ln = parseInt(row.dataset.ln, 10);
      if (ln > 0) {
        toggleBreakpoint(state.secondaryPath, ln);
        renderSecondaryCodeLayer();
      }
    });
  }

  function createGutterRowEl(ln) {
    const gRow = document.createElement("div");
    gRow.className = "gutter-line";
    gRow.dataset.ln = String(ln);
    const bpDot = document.createElement("span");
    bpDot.className = "bp-dot";
    const numSpan = document.createElement("span");
    numSpan.textContent = String(ln);
    gRow.append(bpDot, numSpan);
    return gRow;
  }

  // O(1) Incremental Highlight DOM Patcher: updates ONLY changed line(s) on keystrokes instead of rebuilding the entire file DOM!
  function patchCodeLayerIncremental(containerEl, cacheObj, targetPath, ext, wordWrap, lines, lineClasses) {
    const needFull =
      cacheObj.path !== targetPath ||
      cacheObj.ext !== ext ||
      cacheObj.wordWrap !== wordWrap ||
      containerEl.children.length !== cacheObj.lines.length ||
      cacheObj.lines.length === 0;

    if (needFull) {
      const parts = new Array(lines.length);
      for (let i = 0; i < lines.length; i++) {
        parts[i] = `<div class="${lineClasses[i]}">${highlightLine(lines[i], ext)}</div>`;
      }
      containerEl.innerHTML = parts.join("");
      cacheObj.path = targetPath;
      cacheObj.ext = ext;
      cacheObj.wordWrap = wordWrap;
      cacheObj.lines = lines.slice();
      cacheObj.classes = lineClasses.slice();
      return;
    }

    const oldLen = cacheObj.lines.length;
    const newLen = lines.length;

    if (newLen === oldLen) {
      const kids = containerEl.children;
      for (let i = 0; i < newLen; i++) {
        if (lines[i] !== cacheObj.lines[i]) {
          kids[i].innerHTML = highlightLine(lines[i], ext);
          cacheObj.lines[i] = lines[i];
        }
        if (lineClasses[i] !== cacheObj.classes[i]) {
          kids[i].className = lineClasses[i];
          cacheObj.classes[i] = lineClasses[i];
        }
      }
      return;
    }

    if (Math.abs(newLen - oldLen) <= 36) {
      const oldLines = cacheObj.lines;
      const oldClasses = cacheObj.classes;
      let prefix = 0;
      while (
        prefix < oldLen &&
        prefix < newLen &&
        lines[prefix] === oldLines[prefix] &&
        lineClasses[prefix] === oldClasses[prefix]
      ) {
        prefix++;
      }
      let suffix = 0;
      while (
        suffix < oldLen - prefix &&
        suffix < newLen - prefix &&
        lines[newLen - 1 - suffix] === oldLines[oldLen - 1 - suffix] &&
        lineClasses[newLen - 1 - suffix] === oldClasses[oldLen - 1 - suffix]
      ) {
        suffix++;
      }

      const removeCount = oldLen - prefix - suffix;
      for (let r = 0; r < removeCount; r++) {
        if (containerEl.children[prefix]) {
          containerEl.children[prefix].remove();
        }
      }

      const insertEnd = newLen - suffix;
      if (insertEnd > prefix) {
        const frag = document.createDocumentFragment();
        for (let i = prefix; i < insertEnd; i++) {
          const div = document.createElement("div");
          div.className = lineClasses[i];
          div.innerHTML = highlightLine(lines[i], ext);
          frag.appendChild(div);
        }
        const refNode = containerEl.children[prefix] || null;
        containerEl.insertBefore(frag, refNode);
      }

      cacheObj.lines = lines.slice();
      cacheObj.classes = lineClasses.slice();
      return;
    }

    // Large multi-line paste/replace (> 36 lines delta)
    const parts = new Array(newLen);
    for (let i = 0; i < newLen; i++) {
      parts[i] = `<div class="${lineClasses[i]}">${highlightLine(lines[i], ext)}</div>`;
    }
    containerEl.innerHTML = parts.join("");
    cacheObj.lines = lines.slice();
    cacheObj.classes = lineClasses.slice();
  }

  function patchGutterLayerIncremental(gutterBox, cacheObj, lineCount, curLine, dbgLine, bpSet, fileDiags, showCurLine) {
    const curCount = gutterBox.children.length;
    if (curCount === 0 && lineCount > 0) {
      const frag = document.createDocumentFragment();
      for (let ln = 1; ln <= lineCount; ln++) {
        frag.appendChild(createGutterRowEl(ln));
      }
      gutterBox.appendChild(frag);
      cacheObj.gutterStates = new Array(lineCount).fill("");
    } else if (curCount < lineCount) {
      const frag = document.createDocumentFragment();
      for (let ln = curCount + 1; ln <= lineCount; ln++) {
        frag.appendChild(createGutterRowEl(ln));
        cacheObj.gutterStates.push("");
      }
      gutterBox.appendChild(frag);
    } else if (curCount > lineCount) {
      for (let k = curCount; k > lineCount; k--) {
        gutterBox.lastElementChild?.remove();
      }
      cacheObj.gutterStates.length = lineCount;
    }

    const gKids = gutterBox.children;
    for (let i = 0; i < lineCount; i++) {
      const ln = i + 1;
      const isAct = showCurLine && ln === curLine;
      const hasBp = bpSet.has(ln);
      const isDbg = ln === dbgLine;
      const diag = fileDiags.get(ln);

      // 99.9% of rows have default empty stateKey "" — zero string concat & zero DOM touches!
      const stateKey = !isAct && !hasBp && !isDbg && !diag
        ? ""
        : `${isAct ? "A" : ""}${hasBp ? "B" : ""}${isDbg ? "D" : ""}${diag ? `:${diag.code}:${diag.message}` : ""}`;

      if (cacheObj.gutterStates[i] !== stateKey) {
        const gRow = gKids[i];
        gRow.className = "gutter-line"
          + (isAct ? " active-line" : "")
          + (hasBp ? " has-bp" : "")
          + (isDbg ? " debug-line" : "");
        gRow.title = diag ? `[${diag.code}] ${diag.message}` : "";
        const numSpan = gRow.lastElementChild;
        const wantNum = isDbg ? "▶" : String(ln);
        if (numSpan && numSpan.textContent !== wantNum) {
          numSpan.textContent = wantNum;
        }
        cacheObj.gutterStates[i] = stateKey;
      }
    }
  }

  function schedulePrimaryMinimapRepaint(immediate = false) {
    if (immediate) {
      clearTimeout(minimapRepaintTimer);
      minimapStaticDirty = true;
      drawMinimapViewport();
      return;
    }
    clearTimeout(minimapRepaintTimer);
    minimapRepaintTimer = setTimeout(() => {
      minimapStaticDirty = true;
      drawMinimapViewport();
    }, 220);
  }

  function scheduleSecondaryMinimapRepaint(immediate = false) {
    if (immediate) {
      clearTimeout(secMinimapRepaintTimer);
      secMinimapStaticDirty = true;
      drawSecondaryMinimapViewport();
      return;
    }
    clearTimeout(secMinimapRepaintTimer);
    secMinimapRepaintTimer = setTimeout(() => {
      secMinimapStaticDirty = true;
      drawSecondaryMinimapViewport();
    }, 220);
  }

  function renderEditorLayer() {
    const curTab = getActiveTab();
    if (curTab && !isTabUsingCodeEditor(curTab)) {
      return;
    }
    const src = textarea.value;
    const lines = src.split("\n");
    const ext = currentFileExt(state.activePath).toLowerCase();
    const { line: curLine } = getCursorLineCol();
    const fileChanged = lastRenderedPath !== state.activePath;

    const fileDiags = new Map();
    for (const d of getAllDiagnostics()) {
      if (d.file === state.activePath) {
        const ln = d.span?.start?.line || 1;
        if (!fileDiags.has(ln) || d.severity === "error") {
          fileDiags.set(ln, d);
        }
      }
    }

    const bpSet = state.breakpoints[state.activePath] || new Set();
    const dbgLine = (state.debugSession && state.debugSession.status === "paused" && state.debugSession.file === state.activePath)
      ? state.debugSession.line
      : -1;

    const lineClasses = new Array(lines.length);
    for (let i = 0; i < lines.length; i++) {
      const ln = i + 1;
      const diag = fileDiags.get(ln);
      let cls = "code-line";
      if (ln === curLine) cls += " cur-line";
      if (ln === dbgLine) cls += " dbg-exec-line";
      if (diag) cls += diag.severity === "error" ? " diag-err" : " diag-warn";
      lineClasses[i] = cls;
    }

    const wrapOn = Boolean(state.settings.wordWrap);
    patchCodeLayerIncremental(highlightContent, primaryLayerCache, state.activePath, ext, wrapOn, lines, lineClasses);
    patchGutterLayerIncremental(gutterContent, primaryLayerCache, lines.length, curLine, dbgLine, bpSet, fileDiags, true);

    if (wrapOn) {
      const hKids = highlightContent.children;
      const gKids = gutterContent.children;
      const count = Math.min(hKids.length, gKids.length);
      for (let i = 0; i < count; i++) {
        const rowPx = hKids[i].offsetHeight;
        if (rowPx > 0) gKids[i].style.height = rowPx + "px";
      }
    }

    const prevLine = lastRenderedCurLine;
    lastRenderedCurLine = curLine;
    lastRenderedPath = state.activePath;
    cachedMinimap = { lines, fileDiags, bpSet };
    schedulePrimaryMinimapRepaint(fileChanged);

    if (findState.open && findState.group === "left") {
      renderFindMatchOverlay();
    }
    syncEditorScroll();
    if (fileChanged || prevLine !== curLine || fileDiags.has(curLine) || !$("quickFixBar").classList.contains("hidden")) {
      renderBreadcrumbsAndQuickFix(curLine, fileDiags.get(curLine));
    }
  }

  // O(1) active-line class swap on cursor click / arrow keys (0.02ms instead of full file DOM rebuild!)
  function updateActiveEditorLineFast() {
    const curTab = getActiveTab();
    if (!curTab || !isTabUsingCodeEditor(curTab)) return;
    if (lastRenderedPath !== state.activePath || highlightContent.children.length === 0) {
      renderEditorLayer();
      return;
    }
    const { line: curLine } = getCursorLineCol();
    if (curLine === lastRenderedCurLine) return;

    const prevIdx = lastRenderedCurLine - 1;
    const nextIdx = curLine - 1;
    if (prevIdx >= 0 && prevIdx < highlightContent.children.length) {
      highlightContent.children[prevIdx].classList.remove("cur-line");
      primaryLayerCache.classes[prevIdx] = highlightContent.children[prevIdx].className;
    }
    if (prevIdx >= 0 && prevIdx < gutterContent.children.length) {
      gutterContent.children[prevIdx].classList.remove("active-line");
      primaryLayerCache.gutterStates[prevIdx] = "__dirty__";
    }
    if (nextIdx >= 0 && nextIdx < highlightContent.children.length) {
      highlightContent.children[nextIdx].classList.add("cur-line");
      primaryLayerCache.classes[nextIdx] = highlightContent.children[nextIdx].className;
    }
    if (nextIdx >= 0 && nextIdx < gutterContent.children.length) {
      gutterContent.children[nextIdx].classList.add("active-line");
      primaryLayerCache.gutterStates[nextIdx] = "__dirty__";
    }
    lastRenderedCurLine = curLine;
    const lineDiag = cachedMinimap.fileDiags?.get(curLine);
    renderBreadcrumbsAndQuickFix(curLine, lineDiag);
  }

  function renderBreadcrumbsAndQuickFix(curLine, lineDiag) {
    const bc = $("breadcrumbs");
    if (!state.activePath) {
      bc.textContent = "";
    } else {
      const parts = [state.config.name, ...state.activePath.split("/")];
      // Find enclosing function or type in outline
      let enclosing = "";
      for (const sym of state.outline || []) {
        if (sym.span && curLine >= sym.span.start.line && curLine <= sym.span.end.line) {
          enclosing = (sym.kind === "function" ? "ƒ " : "◆ ") + sym.name;
          break;
        }
      }
      if (enclosing) parts.push(enclosing);
      bc.innerHTML = parts.map((p) => `<span>${escapeHTML(p)}</span>`).join('<span style="opacity:0.45">›</span>');
    }

    const qfBar = $("quickFixBar");
    qfBar.innerHTML = "";
    if (lineDiag) {
      qfBar.classList.remove("hidden");
      const msgSpan = document.createElement("span");
      msgSpan.style.color = lineDiag.severity === "error" ? "var(--err-red)" : "var(--warn-amber)";
      msgSpan.textContent = `💡 [${lineDiag.code}] ${lineDiag.message}`;
      qfBar.appendChild(msgSpan);

      for (const fix of lineDiag.quickFixes || []) {
        const btn = document.createElement("button");
        btn.className = "qf-btn";
        btn.textContent = fix.title;
        btn.onclick = () => applyQuickFix(fix);
        qfBar.appendChild(btn);
      }
    } else {
      qfBar.classList.add("hidden");
    }
  }

  function applyQuickFix(fix, explicitPath = "") {
    if (fix.switchMode) {
      switchTargetMode(fix.switchMode);
      return;
    }
    const targetPath = explicitPath || state.activePath;
    const tab = state.tabs.find((t) => t.path === targetPath) || getActiveTab();
    if (!tab) return;
    const lines = tab.content.split("\n");
    const sLine = fix.span.start.line - 1;
    const eLine = fix.span.end.line - 1;
    if (sLine < 0 || sLine >= lines.length || eLine < sLine || eLine >= lines.length) return;

    const c1 = Math.max(0, fix.span.start.column - 1);
    const c2 = Math.max(0, fix.span.end.column - 1);
    if (sLine === eLine) {
      const row = lines[sLine];
      if (fix.replacement === "" && c1 === 0 && c2 >= row.length) {
        lines.splice(sLine, 1);
      } else {
        lines[sLine] = row.slice(0, c1) + fix.replacement + row.slice(Math.max(c1, c2));
      }
    } else {
      const merged = lines[sLine].slice(0, c1) + fix.replacement + lines[eLine].slice(c2);
      lines.splice(sLine, eLine - sLine + 1, ...merged.split("\n"));
    }
    const updatedSrc = lines.join("\n");
    syncBufferAcrossGroups(tab.path, updatedSrc, false);
    if (state.activePath === tab.path && isTabUsingCodeEditor(tab)) {
      applyActiveBufferUpdate(updatedSrc, { markSaved: false });
    } else if (state.splitOpen && state.secondaryPath === tab.path && secTextarea) {
      secTextarea.value = updatedSrc;
      renderSecondaryCodeLayer();
    }
    if (isJSErlangFilePath(tab.path)) {
      runLangAnalyzeNow(tab.path, updatedSrc);
    } else {
      triggerLiveAnalyze();
    }
    toast(`💡 クイックフィックスを適用しました: ${fix.title}`);
  }

  // ==================== AUTHENTIC VS CODE MINIMAP VIEWPORT SLIDER ENGINE ====================
  const primaryMinimapUI = { hovering: false, overSlider: false, dragging: false, grabOffset: 0 };
  const secondaryMinimapUI = { hovering: false, overSlider: false, dragging: false, grabOffset: 0 };

  function computeMinimapMetrics(canvasEl, taEl, lineCount) {
    const h = Math.max(1, canvasEl.height || canvasEl.clientHeight || 1);
    const w = Math.max(1, canvasEl.width || canvasEl.clientWidth || 76);
    const count = Math.max(1, lineCount || 1);
    const rowH = count <= 140 ? 3 : 2;
    const rawContentH = count * rowH + 12;
    const maxScrollTop = Math.max(0, taEl.scrollHeight - taEl.clientHeight);
    const scrollRatio = maxScrollTop > 0 ? Math.max(0, Math.min(1, taEl.scrollTop / maxScrollTop)) : 0;

    // Visible fraction of the buffer inside the editor viewport
    const visibleFrac = taEl.scrollHeight > 0
      ? Math.min(1, taEl.clientHeight / Math.max(1, taEl.scrollHeight))
      : 1;

    const trackH = Math.min(h, Math.max(36, rawContentH));
    const vpHeight = Math.min(trackH, Math.max(24, Math.round(visibleFrac * trackH)));
    const sliderTravel = Math.max(0, trackH - vpHeight);
    const vpTop = Math.round(scrollRatio * sliderTravel);

    // When file is taller than the minimap canvas, scroll minimap content proportionally just like VS Code!
    const minimapOverflow = Math.max(0, rawContentH - h);
    const minimapScrollY = Math.round(scrollRatio * minimapOverflow);

    return { w, h, rowH, rawContentH, trackH, vpTop, vpHeight, sliderTravel, maxScrollTop, minimapScrollY };
  }

  function paintMinimapLinesToCanvas(offCanvas, cacheObj, w, contentH, rowH) {
    const targetH = Math.min(16384, Math.max(1, contentH));
    if (offCanvas.width !== w || offCanvas.height !== targetH) {
      offCanvas.width = w;
      offCanvas.height = targetH;
    }
    const ctx = offCanvas.getContext("2d");
    ctx.clearRect(0, 0, w, targetH);

    const { lines, fileDiags, bpSet } = cacheObj;
    for (let i = 0; i < lines.length; i++) {
      const y = i * rowH + 4;
      if (y > targetH) break;
      const line = lines[i];
      const trimmed = line.trim();
      if (trimmed) {
        const indent = line.length - line.trimStart().length;
        const x = Math.min(26, 4 + indent * 1.5);
        const len = Math.min(w - x - 6, trimmed.length * 1.1);

        if (trimmed.startsWith("//") || trimmed.startsWith("%") || trimmed.startsWith("/*") || trimmed.startsWith("*")) {
          ctx.fillStyle = "rgba(106, 153, 85, 0.58)";
        } else if (
          trimmed.startsWith("pub ") ||
          trimmed.startsWith("fn ") ||
          trimmed.startsWith("type ") ||
          trimmed.startsWith("export ") ||
          trimmed.startsWith("function ") ||
          trimmed.startsWith("async function ") ||
          trimmed.startsWith("class ") ||
          trimmed.startsWith("-module(") ||
          trimmed.startsWith("-export(")
        ) {
          ctx.fillStyle = "rgba(86, 156, 214, 0.82)";
        } else if (trimmed.startsWith("import ") || trimmed.startsWith("-include") || trimmed.startsWith("-record(") || trimmed.startsWith("-spec")) {
          ctx.fillStyle = "rgba(78, 201, 176, 0.72)";
        } else {
          ctx.fillStyle = "rgba(195, 200, 210, 0.36)";
        }

        ctx.fillRect(x, y, Math.max(4, len), Math.max(1.2, rowH - 0.8));
      }
      const diag = fileDiags.get(i + 1);
      if (diag) {
        ctx.fillStyle = diag.severity === "error" ? "#f14c4c" : "#cca700";
        ctx.fillRect(w - 7, y, 6, Math.max(2, rowH));
      }
      if (bpSet.has(i + 1)) {
        ctx.fillStyle = "#e51400";
        ctx.fillRect(0, y, 4, Math.max(2, rowH));
      }
    }
  }

  function renderMinimapCanvasSurface(canvasEl, offCanvas, cacheObj, isDirtyFlag, taEl, uiState) {
    if (!state.settings.minimap || !canvasEl || !taEl) return false;
    const m = computeMinimapMetrics(canvasEl, taEl, cacheObj.lines.length);
    const neededOffH = Math.min(16384, Math.max(m.h, m.rawContentH));
    if (isDirtyFlag || offCanvas.width !== m.w || offCanvas.height !== neededOffH) {
      paintMinimapLinesToCanvas(offCanvas, cacheObj, m.w, neededOffH, m.rowH);
    }

    const ctx = canvasEl.getContext("2d");
    ctx.clearRect(0, 0, m.w, m.h);
    ctx.drawImage(offCanvas, 0, m.minimapScrollY, m.w, m.h, 0, 0, m.w, m.h);

    // Draw VS Code orange/gold Find Match overview ticks on Minimap when Find is open on this pane
    const isTargetFindPane = findState.open && findState.matches.length > 0 &&
      ((taEl === textarea && findState.group === "left") || (taEl === secTextarea && findState.group === "right"));
    if (isTargetFindPane) {
      const activeMatch = findState.matches[findState.activeIndex] || null;
      let lastDrawnLine = -1;
      for (let i = 0; i < findState.matches.length; i++) {
        const fm = findState.matches[i];
        const isCur = activeMatch === fm;
        if (!isCur && fm.line === lastDrawnLine) continue;
        lastDrawnLine = fm.line;
        const y = (fm.line - 1) * m.rowH + 4 - m.minimapScrollY;
        if (y < -4 || y > m.h + 4) continue;
        ctx.fillStyle = isCur ? "#f2c94c" : "rgba(234, 134, 22, 0.85)";
        ctx.fillRect(Math.max(8, Math.floor(m.w * 0.48)), y, Math.max(8, Math.floor(m.w * 0.38)), Math.max(2, m.rowH));
      }
    }

    // Draw authentic VS Code shaded viewport slider thumb
    if (uiState.dragging) {
      ctx.fillStyle = "rgba(130, 145, 165, 0.36)";
      ctx.strokeStyle = "rgba(0, 120, 212, 0.88)";
    } else if (uiState.overSlider) {
      ctx.fillStyle = "rgba(135, 135, 135, 0.30)";
      ctx.strokeStyle = "rgba(180, 180, 180, 0.52)";
    } else if (uiState.hovering) {
      ctx.fillStyle = "rgba(121, 121, 121, 0.24)";
      ctx.strokeStyle = "rgba(160, 160, 160, 0.38)";
    } else {
      ctx.fillStyle = "rgba(121, 121, 121, 0.17)";
      ctx.strokeStyle = "rgba(150, 150, 150, 0.24)";
    }
    ctx.fillRect(0, m.vpTop, m.w, m.vpHeight);
    ctx.strokeRect(0.5, m.vpTop + 0.5, m.w - 1, Math.max(1, m.vpHeight - 1));
    return true;
  }

  function drawMinimapViewport() {
    if (renderMinimapCanvasSurface(minimap, minimapOffscreen, cachedMinimap, minimapStaticDirty, textarea, primaryMinimapUI)) {
      minimapStaticDirty = false;
    }
  }

  function drawSecondaryMinimapViewport() {
    if (!secMinimap || !secTextarea || !state.splitOpen) return;
    if (renderMinimapCanvasSurface(secMinimap, secMinimapOffscreen, cachedSecMinimap, secMinimapStaticDirty, secTextarea, secondaryMinimapUI)) {
      secMinimapStaticDirty = false;
    }
  }

  function bindVSCodeMinimapSlider(canvasEl, getTa, getCache, uiState, syncFn, drawFn) {
    if (!canvasEl) return;

    const clientYToCanvasY = (clientY) => {
      const rect = canvasEl.getBoundingClientRect();
      const scaleY = (canvasEl.height || rect.height || 1) / Math.max(1, rect.height);
      return (clientY - rect.top) * scaleY;
    };

    const applyDraggedSliderTop = (desiredVpTop) => {
      const taEl = getTa();
      if (!taEl) return;
      const m = computeMinimapMetrics(canvasEl, taEl, getCache().lines.length);
      if (m.sliderTravel <= 0 || m.maxScrollTop <= 0) {
        taEl.scrollTop = 0;
      } else {
        const ratio = Math.max(0, Math.min(1, desiredVpTop / m.sliderTravel));
        taEl.scrollTop = Math.round(ratio * m.maxScrollTop);
      }
      syncFn();
    };

    canvasEl.addEventListener("pointermove", (e) => {
      const taEl = getTa();
      if (!taEl) return;
      const y = clientYToCanvasY(e.clientY);
      if (uiState.dragging) {
        applyDraggedSliderTop(y - uiState.grabOffset);
        return;
      }
      const m = computeMinimapMetrics(canvasEl, taEl, getCache().lines.length);
      const over = y >= m.vpTop && y <= m.vpTop + m.vpHeight;
      const changed = !uiState.hovering || uiState.overSlider !== over;
      uiState.hovering = true;
      uiState.overSlider = over;
      canvasEl.style.cursor = over ? "grab" : "pointer";
      if (changed) drawFn();
    });

    canvasEl.addEventListener("pointerleave", () => {
      if (uiState.dragging) return;
      uiState.hovering = false;
      uiState.overSlider = false;
      canvasEl.style.cursor = "pointer";
      drawFn();
    });

    canvasEl.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      const taEl = getTa();
      if (!taEl) return;
      e.preventDefault();
      try {
        canvasEl.setPointerCapture(e.pointerId);
      } catch (_) {}
      const y = clientYToCanvasY(e.clientY);
      const m = computeMinimapMetrics(canvasEl, taEl, getCache().lines.length);
      uiState.dragging = true;
      uiState.hovering = true;
      document.body.classList.add("is-minimap-dragging");
      canvasEl.style.cursor = "grabbing";

      if (y >= m.vpTop && y <= m.vpTop + m.vpHeight) {
        // Grabbed inside viewport slider -> lock exact thumb offset (zero jump, 1:1 tracking!)
        uiState.grabOffset = y - m.vpTop;
        drawFn();
      } else {
        // Clicked outside slider -> center slider smoothly on clicked position and continue tracking!
        uiState.grabOffset = m.vpHeight / 2;
        applyDraggedSliderTop(y - uiState.grabOffset);
      }
    });

    const endMinimapDrag = (e) => {
      if (!uiState.dragging) return;
      uiState.dragging = false;
      document.body.classList.remove("is-minimap-dragging");
      try {
        if (e && e.pointerId !== undefined) canvasEl.releasePointerCapture(e.pointerId);
      } catch (_) {}
      canvasEl.style.cursor = uiState.overSlider ? "grab" : "pointer";
      drawFn();
    };

    canvasEl.addEventListener("pointerup", endMinimapDrag);
    canvasEl.addEventListener("pointercancel", endMinimapDrag);
  }

  bindVSCodeMinimapSlider(
    minimap,
    () => textarea,
    () => cachedMinimap,
    primaryMinimapUI,
    syncEditorScroll,
    drawMinimapViewport
  );

  // ==================== LIVE SEMANTIC ANALYSIS & INTELLISENSE ====================
  function scheduleLangAnalyze(targetPath = "", explicitContent = undefined) {
    clearTimeout(langAnalyzeTimer);
    clearTimeout(langAnalyzeFullTimer);
    const path = targetPath || state.activePath;
    if (!isJSErlangFilePath(path)) return;
    // Fast 0.2ms in-memory Go grammar & lint check without spawning external node/erlc child processes
    langAnalyzeTimer = setTimeout(() => runLangAnalyzeNow(path, explicitContent, true), 180);
    // Optional full V8 / erlc verification only after 950ms of idle pause
    langAnalyzeFullTimer = setTimeout(() => runLangAnalyzeNow(path, undefined, false), 950);
  }

  async function runLangAnalyzeNow(targetPath = "", explicitContent = undefined, fastLive = false) {
    const path = targetPath || state.activePath;
    if (!isJSErlangFilePath(path)) return;
    const leftTab = state.tabs.find((t) => t.path === path);
    const rightTab = state.rightTabs.find((t) => t.path === path);
    const content = explicitContent !== undefined
      ? explicitContent
      : (leftTab ? leftTab.content : rightTab ? rightTab.content : "");

    if (langAnalyzeAbort) langAnalyzeAbort.abort();
    langAnalyzeAbort = new AbortController();
    const sig = langAnalyzeAbort.signal;

    try {
      const res = await api("/api/lang/analyze", {
        signal: sig,
        body: {
          path,
          content,
          fastLive: Boolean(fastLive),
          unsaved: collectUnsavedMap(),
        },
      });
      if (sig.aborted) return;

      if (leftTab) leftTab.langAnalysis = res;
      if (rightTab) rightTab.langAnalysis = res;

      if (Array.isArray(res.diagnostics) && res.diagnostics.length > 0) {
        state.clientDiagnostics[path] = res.diagnostics;
      } else {
        delete state.clientDiagnostics[path];
      }

      const activeTab = getActiveTab();
      if (activeTab && activeTab.path === path) {
        renderFileModeBar(activeTab);
        renderEditorLayer();
      }
      if (state.splitOpen) {
        if (state.secondaryMode === "lang_map" && state.activePath === path) {
          renderSecondarySplit();
        } else if (state.secondaryMode === "file" && state.secondaryPath === path) {
          renderSecondaryCodeLayer();
        }
      }
      renderDiagnostics();
      if ($("panel-outline")?.classList.contains("active")) {
        renderOutlineAndCompat();
      }
    } catch (err) {
      if (err && err.name === "AbortError") return;
    }
  }

  const JS_COMPLETION_CATALOG = [
    { label: "export function", insertText: "export function ", kind: "keyword", detail: "ES Module 公開関数", documentation: "Gleam の @external(javascript, ...) からも呼び出し可能な ES Module 関数を公開します。" },
    { label: "export const", insertText: "export const ", kind: "keyword", detail: "ES Module 公開定数", documentation: "不変の定数またはアロー関数をモジュール外へ公開します。" },
    { label: "async function", insertText: "async function ", kind: "keyword", detail: "非同期関数 (Promise)", documentation: "await を利用可能な非同期関数を宣言します。" },
    { label: "import", insertText: "import {  } from \"./\";", kind: "keyword", detail: "ES Module インポート", documentation: "他の .mjs / .js モジュールからシンボルを読み込みます。" },
    { label: "console.log", insertText: "console.log(", kind: "function", detail: "console.log(...data)", documentation: "標準出力へデバッグ値・オブジェクトを出力します。" },
    { label: "Promise.all", insertText: "Promise.all([", kind: "function", detail: "Promise.all(iterable)", documentation: "複数の非同期処理を並列実行し、すべての完了を待機します。" },
    { label: "JSON.stringify", insertText: "JSON.stringify(", kind: "function", detail: "JSON.stringify(value, null, 2)", documentation: "JavaScript 値を RFC 8259 JSON 文字列へシリアライズします。" },
    { label: "JSON.parse", insertText: "JSON.parse(", kind: "function", detail: "JSON.parse(text)", documentation: "JSON 文字列をパースしてオブジェクトを復元します。" },
    { label: "structuredClone", insertText: "structuredClone(", kind: "function", detail: "structuredClone(value)", documentation: "オブジェクトや配列をディープコピーします。" },
    { label: "TextEncoder", insertText: "new TextEncoder()", kind: "type", detail: "UTF-8 Encoder", documentation: "文字列を Uint8Array (UTF-8 バイト列) に変換します。" },
    { label: "try ... catch", insertText: "try {\n  \n} catch (err) {\n  console.error(err);\n}", kind: "snippet", detail: "例外ハンドリング", documentation: "例外を安全に捕捉してエラー処理を行います。" },
  ];

  const ERLANG_COMPLETION_CATALOG = [
    { label: "-module", insertText: "-module().", kind: "attr", detail: "-module(name).", documentation: "Erlang モジュール名を宣言します（ファイル名と一致させる必要があります）。" },
    { label: "-export", insertText: "-export([]).", kind: "attr", detail: "-export([fun/arity]).", documentation: "外部および Gleam @external(erlang, ...) から呼び出し可能な公開関数リストを宣言します。" },
    { label: "-spec", insertText: "-spec ", kind: "attr", detail: "-spec fun(ArgType) -> RetType.", documentation: "Dialyzer / 型検査用の関数型仕様 (-spec) を記述します。" },
    { label: "-record", insertText: "-record(state, {}).", kind: "attr", detail: "-record(Name, {field = default}).", documentation: "名前付きフィールドを持つ Erlang レコード構造体を定義します。" },
    { label: "case ... of ... end", insertText: "case Expr of\n    {ok, Value} ->\n        Value;\n    {error, Reason} ->\n        {error, Reason}\nend", kind: "snippet", detail: "パターンマッチ分岐", documentation: "Erlang のパターンマッチによる条件分岐ブロックです。" },
    { label: "receive ... after ... end", insertText: "receive\n    {From, Msg} ->\n        From ! {ok, Msg}\nafter 5000 ->\n    timeout\nend", kind: "snippet", detail: "BEAM メールボックス受信", documentation: "現在の BEAM プロセスのメールボックスからメッセージを受信します。" },
    { label: "io:format", insertText: "io:format(\"~p~n\", [", kind: "function", detail: "io:format(Fmt, Args)", documentation: "標準出力にフォーマット文字列 (~s: 文字列, ~p: 任意の Erlang 項, ~n: 改行) を出力します。" },
    { label: "erlang:system_info", insertText: "erlang:system_info(otp_release)", kind: "function", detail: "erlang:system_info(Item)", documentation: "BEAM VM の OTP リリース番号・スケジューラ数・プロセス上限を取得します。" },
    { label: "lists:map", insertText: "lists:map(fun(X) -> X end, ", kind: "function", detail: "lists:map(Fun, List)", documentation: "リストの各要素に関数を適用した新しいリストを返します。" },
    { label: "lists:foldl", insertText: "lists:foldl(fun(X, Acc) -> Acc end, ", kind: "function", detail: "lists:foldl(Fun, Acc0, List)", documentation: "リストを左から畳み込み計算します。" },
    { label: "maps:get", insertText: "maps:get(", kind: "function", detail: "maps:get(Key, Map, Default)", documentation: "Erlang Map (#{k => v}) から指定キーの値を取得します。" },
    { label: "spawn", insertText: "spawn(fun() ->  end)", kind: "function", detail: "spawn(Fun) -> pid()", documentation: "新しい軽量 BEAM プロセスを生成し PID を返します。" },
    { label: "self", insertText: "self()", kind: "function", detail: "self() -> pid()", documentation: "現在実行中の BEAM プロセス自身の PID を返します。" },
  ];

  function buildLocalJSErlangCompletions(path, prefix) {
    const q = (prefix || "").toLowerCase();
    const curTab = getActiveTab();
    const analysis = curTab && curTab.path === path ? curTab.langAnalysis : null;
    const items = [];
    const seen = new Set();

    if (analysis && Array.isArray(analysis.symbols)) {
      for (const sym of analysis.symbols) {
        const bareName = (sym.name || "").replace(/\/\d+$/, "");
        if (!bareName || seen.has(bareName)) continue;
        if (q && !bareName.toLowerCase().includes(q)) continue;
        seen.add(bareName);
        items.push({
          label: sym.name,
          insertText: sym.kind === "function" ? `${bareName}(` : bareName,
          kind: sym.kind || "function",
          detail: sym.signature || sym.detail || "",
          documentation: `${sym.exported ? "[公開 Export] " : "[ファイル内シンボル] "}行 ${sym.line}`,
        });
      }
    }

    const catalog = isErlangFilePath(path) ? ERLANG_COMPLETION_CATALOG : JS_COMPLETION_CATALOG;
    for (const entry of catalog) {
      if (seen.has(entry.label)) continue;
      if (q && !entry.label.toLowerCase().includes(q) && !entry.insertText.toLowerCase().includes(q)) continue;
      seen.add(entry.label);
      items.push(entry);
    }
    return items.slice(0, 30);
  }

  function triggerLiveAnalyze() {
    clearTimeout(analyzeTimer);
    analyzeTimer = setTimeout(runAnalyzeNow, 260);
  }

  async function runAnalyzeNow() {
    const targetFile = getActiveOrLastFilePath();
    if (analyzeAbort) analyzeAbort.abort();
    analyzeAbort = new AbortController();
    const inspectorOpen = !$("inspectorPane")?.classList.contains("hidden");
    try {
      const res = await api("/api/intel/analyze", {
        signal: analyzeAbort.signal,
        body: {
          activeFile: targetFile,
          target: state.config.target,
          includePreview: inspectorOpen,
          unsaved: collectUnsavedMap(),
        },
      });
      state.diagnostics = res.diagnostics || [];
      state.outline = res.outline || [];
      state.symbolsByModule = res.symbolsByModule || {};
      state.targetSummary = res.targetSummary;
      state.tests = res.tests || [];
      if (res.preview) state.preview = res.preview;

      renderEditorLayer();
      renderDiagnostics();
      if ($("panel-outline")?.classList.contains("active")) renderOutlineAndCompat();
      if ($("panel-testing")?.classList.contains("active")) renderTestsList();
      if (inspectorOpen) renderCompiledInspector();
    } catch (_) {
      // Aborted or non-fatal during rapid typing
    }
  }

  function scheduleAutocomplete() {
    clearTimeout(acTimer);
    acTimer = setTimeout(openAutocomplete, 120);
  }

  async function openAutocomplete() {
    if (isJSErlangFilePath(state.activePath)) {
      const { line, col } = getCursorLineCol();
      const before = textarea.value.slice(0, textarea.selectionStart);
      const m = before.match(/[-:?A-Za-z0-9_$]*$/);
      const prefix = m ? m[0] : "";
      state.acPrefixLen = prefix.length;
      state.acItems = buildLocalJSErlangCompletions(state.activePath, prefix);
      state.acIndex = 0;
      if (state.acItems.length === 0) {
        hideAutocomplete();
        return;
      }
      renderAutocompletePopup(line, col);
      return;
    }
    if (!state.activePath.endsWith(".gleam")) return;
    const { line, col } = getCursorLineCol();
    const before = textarea.value.slice(0, textarea.selectionStart);
    const m = before.match(/[A-Za-z0-9_]*$/);
    state.acPrefixLen = m ? m[0].length : 0;

    if (acAbort) acAbort.abort();
    acAbort = new AbortController();
    try {
      const res = await api("/api/intel/complete", {
        signal: acAbort.signal,
        body: {
          file: state.activePath,
          line,
          col,
          target: state.config.target,
          unsaved: collectUnsavedMap(),
        },
      });
      state.acItems = (res.items || []).slice(0, 35);
      state.acIndex = 0;
      if (state.acItems.length === 0) {
        hideAutocomplete();
        return;
      }
      renderAutocompletePopup(line, col);
    } catch (err) {
      if (err?.name !== "AbortError") hideAutocomplete();
    }
  }

  function renderAutocompletePopup(line, col) {
    const popup = $("autocompletePopup");
    const listEl = $("acList");
    const docEl = $("acDoc");
    listEl.innerHTML = "";

    state.acItems.forEach((it, idx) => {
      const row = document.createElement("div");
      row.className = "ac-item" + (idx === state.acIndex ? " selected" : "");
      const left = document.createElement("div");
      left.className = "ac-left";
      left.innerHTML = `<span class="ac-kind">${escapeHTML(it.kind.slice(0, 4))}</span><span>${escapeHTML(it.label)}</span>`;

      const right = document.createElement("span");
      right.className = "ac-detail";
      right.textContent = it.detail || "";
      row.append(left, right);
      row.onclick = () => acceptAutocomplete(idx);
      listEl.appendChild(row);
    });

    const cur = state.acItems[state.acIndex];
    const badge = cur.targetSupport && cur.targetSupport !== "universal" ? `[${cur.targetSupport.toUpperCase()} Only] ` : "";
    docEl.textContent = badge + (cur.documentation || cur.detail || "");

    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    const top = Math.max(8, Math.min(textarea.clientHeight - 230, line * lineH - textarea.scrollTop + 12));
    const left = Math.max(12, Math.min(textarea.clientWidth - 450, col * 8.2 - textarea.scrollLeft + 8));
    popup.style.top = top + "px";
    popup.style.left = left + "px";
    popup.classList.remove("hidden");
  }

  function hideAutocomplete() {
    $("autocompletePopup").classList.add("hidden");
    state.acItems = [];
  }

  function acceptAutocomplete(index) {
    const item = state.acItems[index];
    if (!item) return;
    const pos = textarea.selectionStart;
    const start = pos - state.acPrefixLen;
    const val = textarea.value;
    textarea.value = val.slice(0, start) + item.insertText + val.slice(pos);
    const newPos = start + item.insertText.length;
    textarea.setSelectionRange(newPos, newPos);
    hideAutocomplete();
    syncEditorMutation();
    textarea.focus();
  }

  // Hover & Go-to-Definition
  textarea.addEventListener("mousemove", (e) => {
    clearTimeout(hoverTimer);
    if (!state.activePath.endsWith(".gleam") && !isJSErlangFilePath(state.activePath)) return;
    hoverTimer = setTimeout(() => showHoverAtMouse(e), 320);
  });

  textarea.addEventListener("mouseleave", () => {
    clearTimeout(hoverTimer);
    if (hoverAbort) hoverAbort.abort();
    $("hoverCard").classList.add("hidden");
  });

  function extractWordAtLineCol(src, line, col) {
    const lines = (src || "").split("\n");
    if (line < 1 || line > lines.length) return "";
    const row = lines[line - 1] || "";
    const idx = Math.max(0, Math.min(row.length - 1, col - 1));
    if (!row || !/[A-Za-z0-9_@?#$:-]/.test(row[idx] || "")) return "";
    let s = idx;
    let e = idx;
    while (s > 0 && /[A-Za-z0-9_@?#$:-]/.test(row[s - 1])) s--;
    while (e + 1 < row.length && /[A-Za-z0-9_@:]/.test(row[e + 1])) e++;
    return row.slice(s, e + 1);
  }

  function buildJSErlangHoverInfo(path, line, col) {
    const curTab = getActiveTab();
    if (!curTab || curTab.path !== path) return null;
    const isErl = isErlangFilePath(path);
    const badge = isErl ? "⚡ Erlang / BEAM" : "🟨 JavaScript / ESM";

    // 1. Check line diagnostics (Grammar / Lint rule details)
    const diags = (state.clientDiagnostics[path] || []).filter((d) => d.span?.start?.line === line);
    const word = extractWordAtLineCol(curTab.content, line, col);
    const analysis = curTab.langAnalysis;

      if (analysis && word) {
      const cleanWord = word.replace(/^[-?#]/, "").split(":")[0];
      const sym = (analysis.symbols || []).find((s) => s.name === cleanWord || s.name.startsWith(cleanWord + "/"));
      if (sym) {
        const ffi = (analysis.ffiLinks || []).find((f) => f.targetFunc === cleanWord);
        const docParts = [];
        if (sym.doc) docParts.push(sym.doc);
        if (sym.clauses > 1) docParts.push(`パターンマッチ関数節: ${sym.clauses} clauses`);
        if (ffi) docParts.push(`✦ Gleam FFI 連携元: ${ffi.gleamFile}:${ffi.line} (pub fn ${ffi.gleamFunction})`);
        if (diags.length > 0) docParts.push(`⚠ [${diags[0].code}] ${diags[0].message}`);
        return {
          signature: sym.signature || sym.name,
          badge: `${badge} — ${sym.exported ? "公開 Export" : "内部定義"} (${path}:${sym.line})`,
          documentation: docParts.join("\n"),
        };
      }
    }

    const cat = isErl ? ERLANG_COMPLETION_CATALOG : JS_COMPLETION_CATALOG;
    if (word) {
      const hit = cat.find((c) => c.label === word || c.label.startsWith(word));
      if (hit) {
        return {
          signature: hit.detail || hit.label,
          badge: `${badge} 標準機能 / 構文`,
          documentation: hit.documentation + (diags[0] ? `\n⚠ [${diags[0].code}] ${diags[0].message}` : ""),
        };
      }
    }

    if (diags.length > 0) {
      const d = diags[0];
      return {
        signature: `[${d.code}] ${d.severity === "error" ? "構文エラー" : "Lint 指摘"}`,
        badge: `${badge} (${path}:${line})`,
        documentation: d.message,
      };
    }
    return null;
  }

  async function showHoverAtMouse(e) {
    const rect = textarea.getBoundingClientRect();
    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    const charW = (state.settings.fontSize || 14) * 0.6;
    const line = Math.floor((e.clientY - rect.top + textarea.scrollTop - 10) / lineH) + 1;
    const col = Math.floor((e.clientX - rect.left + textarea.scrollLeft - 14) / charW) + 1;
    if (line < 1 || col < 1) return;

    if (isJSErlangFilePath(state.activePath)) {
      const info = buildJSErlangHoverInfo(state.activePath, line, col);
      const card = $("hoverCard");
      if (!info) {
        card.classList.add("hidden");
        return;
      }
      card.innerHTML = `
        <div class="hover-sig">${escapeHTML(info.signature)}</div>
        <div style="font-size:11px;margin-bottom:4px;color:var(--info-blue)">${escapeHTML(info.badge)}</div>
        ${info.documentation ? `<div class="hover-doc" style="white-space:pre-line">${escapeHTML(info.documentation)}</div>` : ""}
      `;
      card.style.left = Math.min(textarea.clientWidth - 360, Math.max(10, e.clientX - rect.left + 12)) + "px";
      card.style.top = Math.min(textarea.clientHeight - 130, Math.max(10, e.clientY - rect.top + 16)) + "px";
      card.classList.remove("hidden");
      return;
    }

    if (hoverAbort) hoverAbort.abort();
    hoverAbort = new AbortController();
    const sig = hoverAbort.signal;

    try {
      const res = await api("/api/intel/hover", {
        signal: sig,
        body: { file: state.activePath, line, col, target: state.config.target, unsaved: collectUnsavedMap() },
      });
      if (sig.aborted) return;
      const h = res.hover;
      if (!h) {
        $("hoverCard").classList.add("hidden");
        return;
      }
      const card = $("hoverCard");
      const targetBadge = h.targetSupport === "erlang" ? "⚡ BEAM Only"
        : h.targetSupport === "javascript" ? "🟨 JavaScript Only"
        : "🌐 Universal (BEAM + JS)";
      card.innerHTML = `
        <div class="hover-sig">${escapeHTML(h.signature)}</div>
        <div style="font-size:11px;margin-bottom:4px;color:var(--info-blue)">${targetBadge}${h.definedIn ? " — " + escapeHTML(h.definedIn) : ""}</div>
        ${h.documentation ? `<div class="hover-doc">${escapeHTML(h.documentation)}</div>` : ""}
      `;
      card.style.left = Math.min(textarea.clientWidth - 360, Math.max(10, e.clientX - rect.left + 12)) + "px";
      card.style.top = Math.min(textarea.clientHeight - 130, Math.max(10, e.clientY - rect.top + 16)) + "px";
      card.classList.remove("hidden");
    } catch (err) {
      if (err && err.name === "AbortError") return;
      $("hoverCard").classList.add("hidden");
    }
  }

  async function goToDefinition() {
    const { line, col } = getCursorLineCol();
    const res = await api("/api/intel/definition", {
      body: { file: state.activePath, line, col, unsaved: collectUnsavedMap() },
    });
    if (!res.location) {
      toast("定義が見つかりません (標準ライブラリまたはプリミティブ)");
      return;
    }
    await openFile(res.location.file, res.location.span.start.line, res.location.span.start.column);
  }

  async function findAllReferences() {
    const { line, col } = getCursorLineCol();
    const res = await api("/api/intel/references", {
      body: { file: state.activePath, line, col, unsaved: collectUnsavedMap() },
    });
    const locs = res.locations || [];
    activateSidebar("search");
    const box = $("wsSearchResults");
    box.innerHTML = `<div class="dbg-sec-title">参照箇所 (${locs.length}件)</div>`;
    for (const loc of locs) {
      const item = document.createElement("div");
      item.className = "dbg-item";
      item.innerHTML = `<div><strong>${escapeHTML(loc.file)}:${loc.span.start.line}</strong></div><div style="color:var(--text-muted)">${escapeHTML(loc.preview || "")}</div>`;
      item.onclick = () => openFile(loc.file, loc.span.start.line, loc.span.start.column);
      box.appendChild(item);
    }
  }

  async function reloadWorkspaceAndOpenTabsFromDisk() {
    try {
      const fileTabs = state.tabs.filter((t) => t.kind !== "package" && t.kind !== "git");
      const [stateSnap, ...fileResults] = await Promise.all([
        api("/api/state"),
        ...fileTabs.map((tab) => api(`/api/files/read?path=${encodeURIComponent(tab.path)}`).catch(() => null)),
      ]);
      for (let i = 0; i < fileTabs.length; i++) {
        const tab = fileTabs[i];
        const fileRes = fileResults[i];
        if (fileRes) {
          tab.fileKind = fileRes.kind || tab.fileKind || "text";
          tab.fileMeta = {
            size: fileRes.size || 0,
            ext: fileRes.ext || "",
            mimeType: fileRes.mimeType || "",
            truncated: Boolean(fileRes.truncated),
            sha256: fileRes.sha256 || "",
            pdfPages: fileRes.pdfPages || 0,
            pe: fileRes.pe || null,
          };
          tab.rawBust = Date.now();
          if (tab.fileKind === "binary" || tab.forceHex) {
            tab.hexPatches?.clear();
            await loadHexPage(tab, tab.hexOffset || 0, false);
          } else {
            const contentStr = typeof fileRes.content === "string" ? fileRes.content : "";
            tab.content = contentStr;
            tab.savedContent = contentStr;
            if (tab.path === state.activePath && isTabUsingCodeEditor(tab)) {
              applyActiveBufferUpdate(contentStr, { markSaved: true });
            }
          }
        }
      }
      applyFullState(stateSnap);
      renderTabs();
      const cur = getActiveTab();
      if (cur && cur.kind === "package") {
        renderPackageDetailView(cur.pkgName);
      } else if (cur && cur.kind === "git") {
        renderGitCenterView();
      } else if (cur) {
        updateWorkspaceSurface(cur);
        if (isTabUsingCodeEditor(cur)) renderEditorLayer();
      }
      if (state.splitOpen) renderSecondarySplit();
    } catch (_) {}
  }

  async function renameSymbol() {
    const { line, col } = getCursorLineCol();
    const newName = await askInputModal({
      title: "シンボルの名前変更 (F2)",
      label: "新しい関数 / 変数 / 型名を入力:",
      defaultValue: "",
    });
    if (!newName) return;
    try {
      const res = await api("/api/intel/rename", {
        body: { file: state.activePath, line, col, newName, apply: true, unsaved: collectUnsavedMap() },
      });
      for (const [file, content] of Object.entries(res.updatedFiles || {})) {
        const tab = state.tabs.find((t) => t.path === file);
        if (tab) {
          tab.content = content;
          tab.savedContent = content;
          if (file === state.activePath) {
            applyActiveBufferUpdate(content, { markSaved: true });
          }
        }
      }
      await reloadWorkspaceAndOpenTabsFromDisk();
      toast(`${(res.edits || []).length} 箇所のシンボル名を変更しました`);
    } catch (err) {
      toast("リネーム失敗: " + err.message);
    }
  }

  async function formatActiveDocument() {
    const tab = getActiveTab();
    if (!tab || tab.kind === "package" || tab.kind === "git") return;

    if (tab.fileKind === "json") {
      const check = validateJSONStrict(tab.content);
      if (!check.valid) {
        jumpToLineCol(check.line, check.col);
        toast(`✕ JSON 構文エラーのため整形できません (行 ${check.line}, 列 ${check.col}): ${check.message}`);
        return;
      }
    } else if (tab.fileKind === "csv") {
      const sep = tab.csvSep || detectCSVSeparator(tab.path, tab.content);
      const normalized = serializeCSVGrid(parseCSVGrid(tab.content, sep), sep);
      tab.content = normalized;
      if (isTabUsingCodeEditor(tab)) {
        applyActiveBufferUpdate(normalized, { markSaved: false });
      } else {
        renderCsvTableSurface(tab);
        renderTabs();
      }
      renderFileModeBar(tab);
      toast(`CSV のクォート・区切りを整形しました (${tab.path})`);
      return;
    } else if (tab.fileKind === "binary" || tab.fileKind === "pdf" || tab.fileKind === "image" || tab.forceHex) {
      toast("バイナリ / PDF / 画像ファイルはコード整形の対象外です");
      return;
    }

    try {
      const res = await api("/api/intel/format", {
        body: {
          path: tab.path,
          content: tab.content,
          save: true,
          unsaved: collectUnsavedMap(),
        },
      });
      if (typeof res.formatted === "string") {
        applyActiveBufferUpdate(res.formatted, { markSaved: Boolean(res.saved) });
        if (res.tree) state.tree = res.tree;
        if (res.git) state.git = res.git;
        if (res.diagnostics) state.diagnostics = res.diagnostics;
        if (res.outline) state.outline = res.outline;
        if (res.symbolsByModule) state.symbolsByModule = res.symbolsByModule;
        if (res.targetSummary) state.targetSummary = res.targetSummary;
        if (res.tests) state.tests = res.tests;
        if (res.preview) state.preview = res.preview;

        if (tab.fileKind === "json") {
          updateJSONValidationForTab(tab);
        } else if (isJSErlangFilePath(tab.path)) {
          runLangAnalyzeNow(tab.path, res.formatted);
        }

        renderFileTree();
        renderGitPanel();
        renderEditorLayer();
        renderDiagnostics();
        renderOutlineAndCompat();
        renderTestsList();
        renderCompiledInspector();
        renderStatusBar();
        if (state.splitOpen) renderSecondarySplit();
        const label = tab.fileKind === "json"
          ? `JSON を整形・保存しました (${tab.path})`
          : isErlangFilePath(tab.path)
          ? `Erlang コードを整形・保存しました (${tab.path})`
          : isJavaScriptFilePath(tab.path)
          ? `JavaScript / TypeScript コードを整形・保存しました (${tab.path})`
          : `Gleam コードを整形・反映しました (${tab.path})`;
        toast(res.warning ? "インデント整形を適用しました" : label);
      }
    } catch (err) {
      toast("整形エラー: " + err.message);
    }
  }

  // ==================== SMART CODE EDITOR KEYBOARD & MOUSE WHEEL SCROLL ====================
  textarea.addEventListener("scroll", () => {
    syncEditorScroll();
  });

  function forwardWheelToEditor(e) {
    e.preventDefault();
    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    let dy = e.deltaY;
    let dx = e.deltaX;
    if (e.deltaMode === 1) {
      dy *= lineH;
      dx *= lineH;
    } else if (e.deltaMode === 2) {
      dy *= textarea.clientHeight * 0.85;
    }
    if (e.shiftKey && dx === 0) {
      dx = dy;
      dy = 0;
    }
    textarea.scrollTop += dy;
    textarea.scrollLeft += dx;
    syncEditorScroll();
  }

  gutterEl.addEventListener("wheel", forwardWheelToEditor, { passive: false });
  minimap.addEventListener("wheel", forwardWheelToEditor, { passive: false });

  let priPointerDownScroll = null;
  textarea.addEventListener("pointerdown", () => {
    if (findState.open && findState.group === "left") {
      findState.pendingEditorSelection = null;
    }
    priPointerDownScroll = { top: textarea.scrollTop, left: textarea.scrollLeft };
    setTimeout(() => { priPointerDownScroll = null; }, 0);
  });

  // VS Code-style Code Editor Right-Click Context Menu
  textarea.addEventListener("focus", () => {
    setFocusedEditorGroup("left");
    if (priPointerDownScroll) {
      const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
      if (Math.abs(textarea.scrollTop - priPointerDownScroll.top) > lineH * 2) {
        textarea.scrollTop = priPointerDownScroll.top;
        textarea.scrollLeft = priPointerDownScroll.left;
        syncEditorScroll();
      }
    } else if (findState.open && findState.group === "left" && findState.pendingEditorSelection) {
      const sel = findState.pendingEditorSelection;
      findState.pendingEditorSelection = null;
      const savedTop = textarea.scrollTop;
      const savedLeft = textarea.scrollLeft;
      const maxLen = textarea.value.length;
      textarea.setSelectionRange(Math.min(maxLen, sel.start), Math.min(maxLen, sel.end));
      textarea.scrollTop = savedTop;
      textarea.scrollLeft = savedLeft;
      syncEditorScroll();
      updateCursorStatus();
      updateActiveEditorLineFast();
    }
  });

  textarea.addEventListener("contextmenu", (e) => {
    e.preventDefault();
    setFocusedEditorGroup("left");
    const canRunCur = isRunnableFilePath(state.activePath);
    const isGleamCur = (state.activePath || "").toLowerCase().endsWith(".gleam");
    showVSCodeContextMenu(e.clientX, e.clientY, [
      {
        label: "▶ このファイルを実行 (Run)",
        disabled: !canRunCur,
        run: () => runFile(state.activePath),
      },
      ...(isGleamCur
        ? [{ label: "🐞 このファイルをデバッグ実行", run: () => startDebugging(state.activePath) }]
        : []),
      { sep: true },
      { label: "定義へ移動", kb: "F12", run: () => goToDefinition() },
      { label: "定義を右側の画面で開く", kb: "Ctrl+K F12", run: () => openDefinitionToSide() },
      { label: "すべての参照を検索", kb: "Shift+F12", run: () => findAllReferences() },
      { label: "シンボルの名前変更...", kb: "F2", run: () => renameSymbol() },
      { sep: true },
      { label: "ドキュメントの整形", kb: "Shift+Alt+F", run: () => formatActiveDocument() },
      { label: "行コメントの切り替え", kb: "Ctrl+/", run: () => toggleLineComment() },
      { sep: true },
      { label: "切り取り", kb: "Ctrl+X", run: () => editorCut() },
      { label: "コピー", kb: "Ctrl+C", run: () => editorCopy() },
      { label: "貼り付け", kb: "Ctrl+V", run: () => editorPaste() },
      { sep: true },
      {
        label: "このファイルを右側に分割して表示",
        kb: "Ctrl+\\",
        disabled: !state.activePath || state.activePath.startsWith("pkg:") || state.activePath.startsWith("git:"),
        run: () => splitEditorInDirection("right", state.activePath),
      },
      {
        label: "このファイルを下側に分割して表示 (上下2画面)",
        disabled: !state.activePath || state.activePath.startsWith("pkg:") || state.activePath.startsWith("git:"),
        run: () => splitEditorInDirection("down", state.activePath),
      },
      { label: "エクスプローラーで表示", kb: "Shift+Alt+R", run: () => revealInExplorer(state.activePath) },
    ]);
  });

  // Prevent browser default right-click menu outside custom areas in desktop mode
  window.addEventListener("contextmenu", (e) => {
    if (
      !e.target.closest(".tree-row") &&
      !e.target.closest(".tab-item") &&
      !e.target.closest(".tabs-bar") &&
      e.target !== textarea &&
      e.target !== secTextarea &&
      !e.target.closest("input") &&
      !e.target.closest("textarea")
    ) {
      e.preventDefault();
    }
  });

  textarea.addEventListener("click", (e) => {
    $("hoverCard").classList.add("hidden");
    if (e.ctrlKey || e.metaKey) {
      goToDefinition();
      return;
    }
    if (findState.open && findState.group === "left") {
      findState.pendingEditorSelection = null;
      findState.anchorOffset = textarea.selectionStart || 0;
    }
    hideAutocomplete();
    updateCursorStatus();
    updateActiveEditorLineFast();
  });

  textarea.addEventListener("keyup", (e) => {
    if (e.isComposing || editorComposing || e.keyCode === 229) return;
    if (["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) {
      if (state.acItems.length === 0) {
        updateCursorStatus();
        updateActiveEditorLineFast();
      }
    }
  });

  textarea.addEventListener("compositionstart", () => {
    editorComposing = true;
    clearTimeout(acTimer);
    hideAutocomplete();
  });

  textarea.addEventListener("compositionend", () => {
    editorComposing = false;
    syncEditorMutation();
  });

  textarea.addEventListener("input", (e) => {
    if (e.isComposing || editorComposing) {
      // Lightweight 1-line incremental visual update during Japanese IME composition without firing HTTP/autocomplete
      const tab = getActiveTab();
      if (tab && isTabUsingCodeEditor(tab)) {
        tab.content = textarea.value;
      }
      renderEditorLayer();
      return;
    }
    syncEditorMutation();
    const ch = e.data;
    if (ch === ".") {
      scheduleAutocomplete();
    } else if (ch && /[a-zA-Z_]/.test(ch)) {
      const pos = textarea.selectionStart || 0;
      const tail = textarea.value.slice(Math.max(0, pos - 24), pos);
      const idMatch = tail.match(/[A-Za-z_][A-Za-z0-9_]*$/);
      if (idMatch && idMatch[0].length >= 2) {
        scheduleAutocomplete();
      } else {
        clearTimeout(acTimer);
        hideAutocomplete();
      }
    } else {
      clearTimeout(acTimer);
      hideAutocomplete();
    }
  });

  function syncEditorMutation() {
    if (findState.open && findState.group === "left") {
      findState.pendingEditorSelection = null;
    }
    const tab = getActiveTab();
    const wasDirty = tab ? Boolean(tab._uiDirty) : false;
    if (tab && isTabUsingCodeEditor(tab)) {
      tab.content = textarea.value;
      syncBufferAcrossGroups(tab.path, textarea.value, false);
      if (tab.fileKind === "json") {
        clearTimeout(jsonValidateTimer);
        jsonValidateTimer = setTimeout(() => {
          updateJSONValidationForTab(tab);
          if (state.splitOpen && state.secondaryMode === "json_tree" && state.activePath === tab.path) {
            renderSecondarySplit();
          }
        }, 160);
      } else if (tab.fileKind === "csv") {
        clearTimeout(csvBarTimer);
        csvBarTimer = setTimeout(() => renderFileModeBar(tab), 180);
      }
    }
    const nowDirty = tab ? isTabDirty(tab) : false;
    if (tab) tab._uiDirty = nowDirty;
    if (wasDirty !== nowDirty) {
      renderTabs();
      renderSecondaryTabs();
    }
    updateCursorStatus();
    renderEditorLayer();
    if (findState.open && (findState.group === "left" || state.secondaryPath === state.activePath)) {
      recomputeFindMatches({ pickMode: "keepNearest", reveal: false });
    }
    if (!tab || tab.path.endsWith(".gleam") || tab.path === "gleam.toml") {
      triggerLiveAnalyze();
    } else if (isJSErlangFilePath(tab.path)) {
      scheduleLangAnalyze(tab.path, textarea.value);
    }
    if (state.splitOpen && state.secondaryMode === "file" && state.secondaryPath === state.activePath && secTextarea && document.activeElement !== secTextarea) {
      secTextarea.value = textarea.value;
      renderSecondaryCodeLayer();
    }

    if (state.settings.autoSave) {
      clearTimeout(autoSaveTimer);
      autoSaveTimer = setTimeout(() => saveActiveFile({ isAutoSave: true }), 1100);
    }
  }

  textarea.addEventListener("keydown", (e) => {
    if (e.isComposing || editorComposing || e.keyCode === 229) return;
    // Autocomplete popup navigation
    if (state.acItems.length > 0) {
      if (e.key === "ArrowDown") {
        e.preventDefault();
        state.acIndex = (state.acIndex + 1) % state.acItems.length;
        const { line, col } = getCursorLineCol();
        renderAutocompletePopup(line, col);
        return;
      }
      if (e.key === "ArrowUp") {
        e.preventDefault();
        state.acIndex = (state.acIndex - 1 + state.acItems.length) % state.acItems.length;
        const { line, col } = getCursorLineCol();
        renderAutocompletePopup(line, col);
        return;
      }
      if (e.key === "Enter" || e.key === "Tab") {
        e.preventDefault();
        acceptAutocomplete(state.acIndex);
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        hideAutocomplete();
        return;
      }
    }

    // VS Code Viewport Line Scroll without moving caret (Ctrl+ArrowUp / Ctrl+ArrowDown & Alt+PageUp / Alt+PageDown)
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
      e.preventDefault();
      const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
      textarea.scrollTop += e.key === "ArrowUp" ? -lineH : lineH;
      syncEditorScroll();
      return;
    }
    if (e.altKey && !e.ctrlKey && !e.shiftKey && (e.key === "PageUp" || e.key === "PageDown")) {
      e.preventDefault();
      const step = Math.max(84, Math.floor(textarea.clientHeight * 0.5));
      textarea.scrollTop += e.key === "PageUp" ? -step : step;
      syncEditorScroll();
      return;
    }

    // Ctrl+Space -> trigger IntelliSense
    if (e.ctrlKey && e.code === "Space") {
      e.preventDefault();
      openAutocomplete();
      return;
    }

    // Ctrl+/ -> toggle // line comment
    if ((e.ctrlKey || e.metaKey) && e.key === "/") {
      e.preventDefault();
      toggleLineComment();
      return;
    }

    // Tab / Shift+Tab indentation (2 spaces)
    if (e.key === "Tab") {
      e.preventDefault();
      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const val = textarea.value;
      if (start === end && !e.shiftKey) {
        textarea.value = val.slice(0, start) + "  " + val.slice(end);
        textarea.setSelectionRange(start + 2, start + 2);
      } else {
        const lineStart = val.lastIndexOf("\n", start - 1) + 1;
        const block = val.slice(lineStart, end);
        const edited = block
          .split("\n")
          .map((l) => (e.shiftKey ? l.replace(/^  /, "") : "  " + l))
          .join("\n");
        textarea.value = val.slice(0, lineStart) + edited + val.slice(end);
        textarea.setSelectionRange(lineStart, lineStart + edited.length);
      }
      syncEditorMutation();
      return;
    }

    // Smart Auto-Indent on Enter
    if (e.key === "Enter") {
      e.preventDefault();
      const pos = textarea.selectionStart;
      const val = textarea.value;
      const lineStart = val.lastIndexOf("\n", pos - 1) + 1;
      const curLineText = val.slice(lineStart, pos);
      const indentMatch = curLineText.match(/^\s*/);
      let indent = indentMatch ? indentMatch[0] : "";
      const trimmed = curLineText.trimEnd();
      const nextChar = val[pos];

      const isErl = isErlangFilePath(state.activePath);
      const erlBlockOpen = isErl && /\b(of|begin|receive|try)$/.test(trimmed);
      if (trimmed.endsWith("{") || trimmed.endsWith("(") || trimmed.endsWith("[") || trimmed.endsWith("->") || erlBlockOpen) {
        if ((nextChar === "}" || nextChar === ")" || nextChar === "]") && !trimmed.endsWith("->") && !erlBlockOpen) {
          const insert = "\n" + indent + "  \n" + indent;
          textarea.value = val.slice(0, pos) + insert + val.slice(pos);
          const caret = pos + 1 + indent.length + 2;
          textarea.setSelectionRange(caret, caret);
          syncEditorMutation();
          return;
        }
        indent += isErl ? "    " : "  ";
      }
      const insert = "\n" + indent;
      textarea.value = val.slice(0, pos) + insert + val.slice(pos);
      textarea.setSelectionRange(pos + insert.length, pos + insert.length);
      syncEditorMutation();
      return;
    }

    // Auto-close brackets & quotes
    const pairs = { "{": "}", "(": ")", "[": "]", '"': '"' };
    if (pairs[e.key] && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const start = textarea.selectionStart;
      const end = textarea.selectionEnd;
      const val = textarea.value;
      if (e.key === '"' && val[start] === '"') {
        e.preventDefault();
        textarea.setSelectionRange(start + 1, start + 1);
        return;
      }
      if (start !== end) {
        e.preventDefault();
        const sel = val.slice(start, end);
        textarea.value = val.slice(0, start) + e.key + sel + pairs[e.key] + val.slice(end);
        textarea.setSelectionRange(start + 1, end + 1);
        syncEditorMutation();
      } else if (!/[a-zA-Z0-9_"]/.test(val[start] || "")) {
        e.preventDefault();
        textarea.value = val.slice(0, start) + e.key + pairs[e.key] + val.slice(end);
        textarea.setSelectionRange(start + 1, start + 1);
        syncEditorMutation();
      }
    }
  });

  function toggleLineComment() {
    const val = textarea.value;
    const start = textarea.selectionStart;
    const end = textarea.selectionEnd;
    const lineStart = val.lastIndexOf("\n", start - 1) + 1;
    let lineEnd = val.indexOf("\n", end);
    if (lineEnd < 0) lineEnd = val.length;

    const prefix = commentPrefixForPath(state.activePath);
    const escapedPrefix = prefix.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    const stripRe = new RegExp(`^(\\s*)${escapedPrefix}\\s?`);
    const lines = val.slice(lineStart, lineEnd).split("\n");
    const allCommented = lines.every((l) => l.trim().startsWith(prefix));
    const next = lines
      .map((l) => (allCommented ? l.replace(stripRe, "$1") : l.replace(/^(\s*)/, `$1${prefix} `)))
      .join("\n");

    textarea.value = val.slice(0, lineStart) + next + val.slice(lineEnd);
    textarea.setSelectionRange(lineStart, lineStart + next.length);
    syncEditorMutation();
  }

  function jumpToLineCol(line, col = 1) {
    const lines = textarea.value.split("\n");
    const targetLine = Math.max(1, Math.min(line, lines.length));
    let offset = 0;
    for (let i = 0; i < targetLine - 1; i++) {
      offset += lines[i].length + 1;
    }
    offset += Math.max(0, Math.min(col - 1, lines[targetLine - 1].length));
    textarea.focus();
    textarea.setSelectionRange(offset, offset);
    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    textarea.scrollTop = Math.max(0, (targetLine - 5) * lineH);
    updateCursorStatus();
    renderEditorLayer();
    if (findState.open && (findState.group === "left" || state.secondaryPath === state.activePath)) {
      recomputeFindMatches({ pickMode: "keepNearest", reveal: false });
    }
  }

  function updateCursorStatus() {
    const { line, col } = getCursorLineCol();
    $("stCursor").textContent = `Ln ${line}, Col ${col}`;
  }

  function updateLanguageBadge(path, tab = null) {
    const lower = (path || "").toLowerCase();
    if (tab && (tab.forceHex || tab.fileKind === "binary")) {
      $("stLang").textContent = tab.fileMeta?.pe?.isPe ? "PE Executable (Hex)" : "Binary (Hex)";
      return;
    }
    if (lower.endsWith(".gleam")) $("stLang").textContent = "Gleam";
    else if (lower.endsWith(".toml")) $("stLang").textContent = "TOML";
    else if (lower.endsWith(".pdf")) $("stLang").textContent = "PDF Document";
    else if (lower.endsWith(".csv")) $("stLang").textContent = "Rainbow CSV";
    else if (lower.endsWith(".tsv")) $("stLang").textContent = "Rainbow TSV";
    else if (lower.endsWith(".json") || lower.endsWith(".webmanifest")) $("stLang").textContent = "JSON (RFC 8259)";
    else if (/\.(png|jpg|jpeg|gif|webp|svg|ico|bmp)$/.test(lower)) $("stLang").textContent = "Image";
    else if (lower.endsWith(".mjs")) $("stLang").textContent = "JavaScript (ESM)";
    else if (lower.endsWith(".cjs")) $("stLang").textContent = "JavaScript (CommonJS)";
    else if (lower.endsWith(".js") || lower.endsWith(".jsx")) $("stLang").textContent = "JavaScript";
    else if (lower.endsWith(".d.ts") || lower.endsWith(".ts") || lower.endsWith(".tsx")) $("stLang").textContent = "TypeScript";
    else if (lower.endsWith(".erl")) $("stLang").textContent = "Erlang / OTP";
    else if (lower.endsWith(".hrl")) $("stLang").textContent = "Erlang Header (.hrl)";
    else if (lower.endsWith(".app") || lower.endsWith(".app.src")) $("stLang").textContent = "OTP App Spec";
    else if (lower.endsWith(".md")) $("stLang").textContent = "Markdown";
    else $("stLang").textContent = "Plain Text";
  }

  // ==================== BUILD, RUN & TEST RUNNER ====================
  async function runFile(filePath = "", targetOverride = "") {
    const activeTarget = targetOverride || state.config.target;
    activateBottomTab("output");
    const labelTarget = activeTarget.toUpperCase();
    const targetDesc = filePath ? `${filePath} (Target: ${labelTarget})` : `Project (Target: ${labelTarget})`;
    $("outputMetaBar").textContent = `▶ 実行中... ${targetDesc}`;
    $("outputConsole").textContent = "";
    try {
      const res = await api("/api/run", {
        body: {
          target: activeTarget,
          filePath: filePath || "",
          unsaved: collectUnsavedMap(),
        },
      });
      state.lastExecution = res;
      if (res.beamProcesses) state.beamProcesses = res.beamProcesses;

      const badge = res.target === "javascript" ? "🟨 JavaScript" : "⚡ BEAM (Erlang)";
      const statusTxt = res.success ? "✓ 正常終了" : `✕ エラー終了 (exit ${res.exitCode})`;
      const fileTag = filePath ? ` [${filePath}]` : "";
      $("outputMetaBar").textContent = `${badge}${fileTag} | Engine: ${res.engine} | ${statusTxt} (${res.durationMs.toFixed(2)}ms) | Return: ${res.returnValue || "Nil"}`;
      let out = res.stdout || "";
      if (res.stderr) out += (out ? "\n" : "") + "[stderr]\n" + res.stderr;
      $("outputConsole").textContent = out || "(標準出力なし — 戻り値: " + (res.returnValue || "Nil") + ")";
      renderRuntimeInspector();
      if (filePath) {
        toast(res.success ? `▶ 実行完了: ${filePath}` : `✕ 実行エラー: ${filePath}`);
      }
    } catch (err) {
      $("outputMetaBar").textContent = "実行エラー";
      $("outputConsole").textContent = err.message;
    }
  }

  async function runProject() {
    await runFile("", "");
  }

  async function buildProject() {
    activateBottomTab("output");
    $("outputMetaBar").textContent = `ビルド中... (${state.config.target})`;
    try {
      const res = await api("/api/build", {
        body: { target: state.config.target, unsaved: collectUnsavedMap() },
      });
      $("outputMetaBar").textContent = res.success
        ? `🔨 ビルド成功 (${res.target}) — ${res.generatedFiles?.length || 0} ファイル出力 (${res.durationMs.toFixed(2)}ms)`
        : `✕ ビルド失敗 (${res.target})`;
      $("outputConsole").textContent = (res.logs || "") + (res.generatedFiles ? "\nGenerated Artifacts:\n  " + res.generatedFiles.join("\n  ") : "");
      if (state.settings.includeBuild) refreshFileTree();
    } catch (err) {
      $("outputConsole").textContent = err.message;
    }
  }

  async function runTests(filter = "", compareBoth = false) {
    activateSidebar("testing");
    activateBottomTab("output");
    $("testSummaryBox").textContent = compareBoth ? "JS (Node.js) と BEAM の両ターゲットでテスト比較実行中..." : "テスト実行中...";
    try {
      const res = await api("/api/test", {
        body: { target: state.config.target, filter, compareBoth, unsaved: collectUnsavedMap() },
      });

      if (res.compareBoth) {
        const js = res.comparison.javascript;
        const beam = res.comparison.beam;
        $("testSummaryBox").innerHTML = `
          <div><strong>⚖ 両ターゲット比較結果</strong></div>
          <div style="color:var(--js-text)">🟨 JS (${escapeHTML(js.engine)}): <strong>${js.passed}/${js.total} PASS</strong> (${js.durationMs.toFixed(1)}ms)</div>
          <div style="color:var(--lucy-pink)">⚡ BEAM (${escapeHTML(beam.engine)}): <strong>${beam.passed}/${beam.total} PASS</strong> (${beam.durationMs.toFixed(1)}ms)</div>
        `;
        state.tests = state.config.target === "javascript" ? js.tests : beam.tests;
        renderTestsList(true);
        $("outputMetaBar").textContent = `⚖ 両ターゲット比較テスト完了 — JS: ${js.passed}/${js.total}, BEAM: ${beam.passed}/${beam.total}`;
        $("outputConsole").textContent = formatSuiteLog(js) + "\n" + formatSuiteLog(beam);
        return;
      }

      state.tests = res.tests || [];
      $("testSummaryBox").innerHTML = `
        <div><strong>${res.target === "javascript" ? "🟨 JavaScript" : "⚡ BEAM"}</strong> — ${escapeHTML(res.engine)}</div>
        <div>合計: ${res.total} | <span class="test-pass">成功: ${res.passed}</span> | <span class="test-fail">失敗: ${res.failed}</span> (${res.durationMs.toFixed(1)}ms)</div>
      `;
      renderTestsList(true);
      $("outputMetaBar").textContent = `🧪 テスト完了 (${res.target}): ${res.passed}/${res.total} passed`;
      $("outputConsole").textContent = formatSuiteLog(res);
    } catch (err) {
      $("testSummaryBox").textContent = "テストエラー: " + err.message;
    }
  }

  function formatSuiteLog(suite) {
    const lines = [`=== [${suite.target.toUpperCase()}] ${suite.engine} (${suite.durationMs.toFixed(2)}ms) ===`];
    for (const t of suite.tests || []) {
      lines.push(`  ${t.passed ? "PASS ✓" : "FAIL ✕"}  ${t.module}.${t.name} (${t.durationMs.toFixed(2)}ms)`);
      if (t.error) lines.push(`          ${t.error}`);
    }
    return lines.join("\n");
  }

  function renderTestsList(hasResults = false) {
    const box = $("testList");
    box.innerHTML = "";
    const filter = ($("testFilterInput").value || "").toLowerCase();
    for (const t of state.tests || []) {
      const full = `${t.module}.${t.name}`;
      if (filter && !full.toLowerCase().includes(filter)) continue;
      const row = document.createElement("div");
      row.className = "test-row";
      const badge = hasResults
        ? (t.passed ? '<span class="test-pass">✓ PASS</span>' : '<span class="test-fail">✕ FAIL</span>')
        : '<span style="color:var(--text-dim)">● READY</span>';

      row.innerHTML = `
        <div class="test-row-top">
          <span style="cursor:pointer;font-family:var(--editor-font)" class="t-jump">${escapeHTML(t.name)}</span>
          <div style="display:flex;gap:6px;align-items:center">${badge}<button class="mini-btn t-run" title="このテストのみ実行">▶</button></div>
        </div>
        <div style="font-size:11px;color:var(--text-dim)">${escapeHTML(t.file)}:${t.line}</div>
        ${t.error ? `<div style="color:var(--err-red);font-size:11px;white-space:pre-wrap">${escapeHTML(t.error)}</div>` : ""}
      `;
      row.querySelector(".t-jump").onclick = () => openFile(t.file, t.line, 1);
      row.querySelector(".t-run").onclick = () => runTests(t.name, false);
      box.appendChild(row);
    }
  }

  // ==================== INTERACTIVE STEP DEBUGGER ====================
  function toggleBreakpoint(path, line) {
    if (!path) return;
    if (!state.breakpoints[path]) state.breakpoints[path] = new Set();
    const set = state.breakpoints[path];
    if (set.has(line)) set.delete(line);
    else set.add(line);

    renderEditorLayer();
    renderBreakpointsList();

    if (state.debugSession && state.debugSession.status === "paused") {
      api("/api/debug/breakpoints", {
        body: { sessionId: state.debugSession.sessionId, breakpoints: serializeBreakpoints() },
      }).catch(() => {});
    }
  }

  function serializeBreakpoints() {
    const out = {};
    for (const [file, set] of Object.entries(state.breakpoints)) {
      if (set.size > 0) out[file] = Array.from(set);
    }
    return out;
  }

  function renderBreakpointsList() {
    const box = $("debugBreakpoints");
    box.innerHTML = "";
    const bpMap = serializeBreakpoints();
    let count = 0;
    for (const [file, lines] of Object.entries(bpMap)) {
      for (const ln of lines.sort((a, b) => a - b)) {
        count++;
        const item = document.createElement("div");
        item.className = "dbg-item";
        item.textContent = `🔴 ${file}:${ln}`;
        item.onclick = () => openFile(file, ln, 1);
        box.appendChild(item);
      }
    }
    if (count === 0) {
      box.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim)">ガター(行番号左)をクリックして追加</div>';
    }
  }

  async function startDebugging(filePath = "") {
    activateSidebar("debug");
    const bpMap = serializeBreakpoints();
    const hasAnyBP = Object.keys(bpMap).length > 0;
    try {
      const st = await api("/api/debug/start", {
        body: {
          target: state.config.target,
          filePath: typeof filePath === "string" ? filePath : "",
          breakpoints: bpMap,
          stopOnEntry: !hasAnyBP,
          unsaved: collectUnsavedMap(),
        },
      });
      await applyDebugState(st);
    } catch (err) {
      toast("デバッガ開始エラー: " + err.message);
    }
  }

  async function debugStep(action) {
    if (!state.debugSession) return;
    try {
      const st = await api("/api/debug/step", {
        body: { sessionId: state.debugSession.sessionId, action },
      });
      await applyDebugState(st);
    } catch (err) {
      state.debugSession = null;
      renderDebugPanel();
    }
  }

  async function applyDebugState(st) {
    state.debugSession = st.status === "paused" ? st : null;
    if (st.beamProcesses) {
      state.beamProcesses = st.beamProcesses;
      renderRuntimeInspector();
    }
    if (st.status === "paused" && st.file) {
      await openFile(st.file, st.line, 1);
    } else if (st.status === "completed") {
      activateBottomTab("output");
      $("outputMetaBar").textContent = `🐞 デバッグ実行完了 (Return: ${st.returnValue || "Nil"})`;
      $("outputConsole").textContent = st.stdout || "(完了)";
      toast("デバッグセッションが正常終了しました");
    } else if (st.status === "error") {
      activateBottomTab("debugconsole");
      $("debugConsoleLog").textContent += `\n[Error] ${st.error}\n`;
    }
    renderDebugPanel(st);
    renderEditorLayer();
  }

  async function renderDebugPanel(latestState) {
    const paused = state.debugSession && state.debugSession.status === "paused";
    $("btnDbgContinue").disabled = !paused;
    $("btnDbgStepOver").disabled = !paused;
    $("btnDbgStepInto").disabled = !paused;
    $("btnDbgStepOut").disabled = !paused;
    $("btnDbgStop").disabled = !paused;

    if (paused) {
      $("debugStatusBanner").textContent = `⏸ 一時停止中: ${state.debugSession.file}:${state.debugSession.line}`;
      $("debugStatusBanner").style.color = "var(--js-text)";
    } else if (latestState?.status === "completed") {
      $("debugStatusBanner").textContent = `✓ 実行完了 (戻り値: ${latestState.returnValue || "Nil"})`;
      $("debugStatusBanner").style.color = "var(--ok-green)";
    } else {
      $("debugStatusBanner").textContent = "待機中 — ▶ 開始 またはブレークポイントを設定してデバッグ";
      $("debugStatusBanner").style.color = "var(--text-muted)";
    }

    // Variables
    const varsBox = $("debugVars");
    varsBox.innerHTML = "";
    const vars = paused ? (state.debugSession.variables || []) : [];
    for (const v of vars) {
      const el = document.createElement("div");
      el.className = "dbg-item";
      el.innerHTML = `<span style="color:var(--info-blue)">${escapeHTML(v.name)}</span>: <span style="color:var(--syn-type)">${escapeHTML(v.type)}</span> = <span style="color:var(--ok-green)">${escapeHTML(v.value)}</span>`;
      varsBox.appendChild(el);
    }
    if (vars.length === 0) varsBox.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim)">(スコープ変数なし)</div>';

    // Call Stack
    const stackBox = $("debugStack");
    stackBox.innerHTML = "";
    const frames = paused ? (state.debugSession.callStack || []) : [];
    for (const f of frames) {
      const el = document.createElement("div");
      el.className = "dbg-item";
      el.textContent = `${f.module}.${f.function} (${f.file}:${f.line})`;
      el.onclick = () => openFile(f.file, f.line, 1);
      stackBox.appendChild(el);
    }

    renderBreakpointsList();
    await refreshWatches();
  }

  async function refreshWatches() {
    const box = $("watchList");
    box.innerHTML = "";
    for (let i = 0; i < state.watches.length; i++) {
      const expr = state.watches[i];
      let resultText = "(一時停止中に評価)";
      if (state.debugSession && state.debugSession.status === "paused") {
        try {
          const r = await api("/api/debug/eval", {
            body: { sessionId: state.debugSession.sessionId, expression: expr },
          });
          resultText = r.error ? `Error: ${r.error}` : `${r.value} : ${r.type}`;
        } catch (_) {}
      }
      const row = document.createElement("div");
      row.className = "dbg-item";
      row.style.display = "flex";
      row.style.justifyContent = "space-between";
      row.innerHTML = `<span><strong>${escapeHTML(expr)}</strong> → ${escapeHTML(resultText)}</span><span style="opacity:0.6">✕</span>`;
      row.lastChild.onclick = () => {
        state.watches.splice(i, 1);
        refreshWatches();
      };
      box.appendChild(row);
    }
  }

  // ==================== RIGHT INSPECTOR: COMPILED JS/ERLANG & BEAM/JS VM ====================
  function renderCompiledInspector() {
    const p = state.preview;
    if (!p) {
      lastCompiledCodeKey = "";
      lastDtsCodeKey = "";
      $("compiledCodeView").textContent = "// .gleam ファイルを開くと、リアルタイムで変換後の JavaScript (.mjs) / Erlang (.erl) コードが表示されます。";
      $("dtsCodeView").textContent = "// TypeScript (.d.ts) 型定義プレビュー";
      return;
    }

    const activeIsJS = state.config.target === "javascript";
    const showJS = state.peekOtherTarget ? !activeIsJS : activeIsJS;

    const badge = $("compiledTargetBadge");
    if (showJS) {
      badge.className = "target-pill js";
      badge.textContent = `JavaScript ES Module (${p.moduleName}.mjs)`;
      const key = "js:" + p.moduleName + "\n" + (p.javascript || "");
      if (key !== lastCompiledCodeKey) {
        lastCompiledCodeKey = key;
        $("compiledCodeView").innerHTML = (p.javascript || "")
          .split("\n")
          .map((l) => highlightJSLine(l))
          .join("\n");
      }
    } else {
      badge.className = "target-pill beam";
      badge.textContent = `BEAM / Erlang (${p.moduleName.replace(/\//g, "@")}.erl)`;
      const key = "erl:" + p.moduleName + "\n" + (p.erlang || "");
      if (key !== lastCompiledCodeKey) {
        lastCompiledCodeKey = key;
        $("compiledCodeView").innerHTML = (p.erlang || "")
          .split("\n")
          .map((l) => highlightErlangLine(l))
          .join("\n");
      }
    }

    const dtsKey = p.moduleName + "\n" + (p.typescript || "");
    if (dtsKey !== lastDtsCodeKey && $("ipane-dts")?.classList.contains("active")) {
      lastDtsCodeKey = dtsKey;
      $("dtsCodeView").innerHTML = (p.typescript || "")
        .split("\n")
        .map((l) => highlightJSLine(l))
        .join("\n");
    }
  }

  function renderRuntimeInspector() {
    const box = $("runtimeInspectorBody");
    const isJS = state.config.target === "javascript";

    if (isJS) {
      const nodeInfo = state.toolchain.nodeVersion
        ? `Node.js ${state.toolchain.nodeVersion} (システム検出済み)`
        : "内蔵 JS エバリュエータ";
      box.innerHTML = `
        <div class="proc-card">
          <div class="proc-head"><span>🟨 JavaScript ESM ランタイム</span><span>ACTIVE</span></div>
          <div style="color:var(--text-muted);line-height:1.55">
            <div>実行ランタイム: <strong>${escapeHTML(state.config.jsRuntime || "nodejs")}</strong></div>
            <div>検出バイナリ: <strong>${escapeHTML(nodeInfo)}</strong></div>
            <div>出力形式: <strong>ES Modules (.mjs)</strong></div>
            <div>TypeScript 宣言: <strong>${state.config.typescriptDeclarations ? "有効 (.d.ts 自動生成)" : "無効"}</strong></div>
          </div>
        </div>
        <div class="proc-card">
          <div class="proc-head"><span>FFI & モジュール構成</span></div>
          <div style="color:var(--text-muted);font-size:11.5px;line-height:1.5">
            <code>@external(javascript, "./ffi.mjs", "fn")</code> により V8 / Node.js / ブラウザ API とゼロオーバーヘッドで連携します。<br/>
            <code>▶ 実行</code> ボタンで <code>build/dev/javascript/${escapeHTML(state.config.name)}/</code> にビルドし実機実行します。
          </div>
        </div>
      `;
      return;
    }

    // BEAM Mode Process & Mailbox Inspector
    let procsHTML = "";
    if (state.beamProcesses.length === 0) {
      procsHTML = `<div style="color:var(--text-dim);font-size:12px"><code>▶ 実行 (F5)</code> または <code>デバッグ</code> を実行すると、生成された BEAM 軽量プロセス (PID・Reductions・Mailbox送受信数) がここに表示されます。</div>`;
    } else {
      for (const proc of state.beamProcesses) {
        procsHTML += `
          <div class="proc-card">
            <div class="proc-head">
              <span>⚡ PID ${escapeHTML(proc.pid)}</span>
              <span style="color:var(--ok-green)">${escapeHTML(proc.status)}</span>
            </div>
            <div style="font-size:11.5px;margin-bottom:4px">${escapeHTML(proc.name)}</div>
            <div class="proc-meta">
              <span>Reductions: ${proc.reductions}</span>
              <span>Linked: ${proc.linked ? "Yes" : "No"}</span>
              <span>Sent: ${proc.messagesSent}</span>
              <span>Received: ${proc.messagesReceived}</span>
            </div>
            ${proc.lastMessage ? `<div style="margin-top:4px;font-size:11px;color:var(--info-blue)">Mailbox: ${escapeHTML(proc.lastMessage)}</div>` : ""}
          </div>
        `;
      }
    }

    box.innerHTML = `
      <div class="proc-card">
        <div class="proc-head"><span>⚡ BEAM / OTP スケジューラ</span><span>ACTIVE</span></div>
        <div style="color:var(--text-muted);font-size:11.5px;line-height:1.5">
          エンジン: <strong>${escapeHTML(state.toolchain.erlangVersion ? "Erlang/OTP " + state.toolchain.erlangVersion : "Gleam Studio Native BEAM VM (Go Goroutine Actors)")}</strong><br/>
          <code>gleam/erlang/process</code> の軽量プロセス生成と型付き <code>Subject</code> メッセージパッシングをサポートします。
        </div>
      </div>
      <div class="dbg-sec-title">アクティブ / 直近の BEAM プロセス一覧</div>
      ${procsHTML}
    `;
  }

  // ==================== DIAGNOSTICS, OUTLINE & TARGET MATRIX ====================
  function renderDiagnostics() {
    const list = $("problemsList");
    list.innerHTML = "";
    let errs = 0;
    let warns = 0;
    const allDiags = getAllDiagnostics();

    for (const d of allDiags) {
      if (d.severity === "error") errs++;
      else warns++;

      const row = document.createElement("div");
      row.className = "problem-row";
      const icon = d.severity === "error"
        ? '<span style="color:var(--err-red)">✕</span>'
        : '<span style="color:var(--warn-amber)">⚠</span>';
      row.innerHTML = `
        ${icon}
        <span><strong>[${escapeHTML(d.code)}]</strong> ${escapeHTML(d.message)}</span>
        <span class="prob-loc">${escapeHTML(d.file || "")}:${d.span?.start?.line || 1}:${d.span?.start?.column || 1}</span>
      `;
      row.onclick = () => {
        if (d.file) openFile(d.file, d.span?.start?.line || 1, d.span?.start?.column || 1);
      };
      list.appendChild(row);
    }

    if (allDiags.length === 0) {
      list.innerHTML = `<div style="padding:14px;color:var(--ok-green)">✓ 問題は検出されませんでした (Target: ${state.config.target})</div>`;
    }

    $("problemsBadge").textContent = String(errs + warns);
    $("stDiagnostics").textContent = `✕ ${errs}  ⚠ ${warns}`;
    $("stDiagnostics").style.color = errs > 0 ? "var(--err-red)" : warns > 0 ? "var(--warn-amber)" : "var(--text-muted)";
  }

  function renderOutlineAndCompat() {
    const sum = state.targetSummary;
    if (sum) {
      $("targetCompatCard").innerHTML = `
        <div style="font-weight:700;margin-bottom:5px">🌐 デュアルターゲット互換性サマリ</div>
        <div style="display:flex;gap:6px;flex-wrap:wrap;margin-bottom:6px">
          <span class="target-pill universal">共通: ${sum.universalCount}</span>
          <span class="target-pill beam">BEAM専用: ${sum.beamOnlyCount}</span>
          <span class="target-pill js">JS専用: ${sum.jsOnlyCount}</span>
        </div>
        <div style="font-size:11px;color:var(--text-muted)">
          BEAM ビルド可否: <strong style="color:${sum.beamReady ? "var(--ok-green)" : "var(--warn-amber)"}">${sum.beamReady ? "✓ Ready" : "⚠ JS専用関数あり"}</strong> /
          JS ビルド可否: <strong style="color:${sum.javascriptReady ? "var(--ok-green)" : "var(--warn-amber)"}">${sum.javascriptReady ? "✓ Ready" : "⚠ BEAM専用関数あり"}</strong>
        </div>
      `;

      const fnBox = $("fnCompatList");
      fnBox.innerHTML = "";
      for (const fn of sum.functionBreakdown || []) {
        const cls = fn.support === "erlang" ? "beam" : fn.support === "javascript" ? "js" : "universal";
        const tag = fn.support === "erlang" ? "BEAM" : fn.support === "javascript" ? "JS" : "BOTH";
        const item = document.createElement("div");
        item.className = "outline-item";
        item.style.display = "flex";
        item.style.justifyContent = "space-between";
        item.innerHTML = `<span>${escapeHTML(fn.module)}.<strong>${escapeHTML(fn.function)}</strong></span><span class="target-pill ${cls}">${tag}</span>`;
        item.onclick = () => openFile(fn.file, fn.line, 1);
        fnBox.appendChild(item);
      }
    }

    const outTree = $("outlineTree");
    outTree.innerHTML = "";
    const curTab = getActiveTab();
    if (curTab && isJSErlangFilePath(curTab.path)) {
      const langSyms = curTab.langAnalysis?.symbols || [];
      const accentColor = isErlangFilePath(curTab.path) ? "var(--beam-accent)" : "var(--js-text)";
      for (const s of langSyms) {
        const el = document.createElement("div");
        el.className = "outline-item";
        el.style.display = "flex";
        el.style.alignItems = "center";
        el.style.justifyContent = "space-between";
        el.style.gap = "6px";
        const ico = s.kind === "class" || s.kind === "type" ? "◆"
          : s.kind === "record" ? "#"
          : s.kind === "macro" ? "?"
          : s.kind === "constant" ? "π"
          : "ƒ";
        const badge = s.exported
          ? '<span class="lang-pill export">EXPORT</span>'
          : `<span style="color:var(--text-dim);font-size:10.5px">Ln ${s.line}</span>`;
        const subInfo = s.clauses > 1 ? `(${s.clauses}節)` : (s.arity !== undefined && isErlangFilePath(curTab.path) && !String(s.name).includes("/") ? `/${s.arity}` : "");
        el.innerHTML = `
          <span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">
            <span style="color:${accentColor}">${ico}</span>
            <strong>${escapeHTML(s.name)}</strong>
            <span style="color:var(--text-dim);font-size:11px">${escapeHTML(subInfo)}</span>
          </span>
          ${badge}
        `;
        el.onclick = () => jumpToLineCol(s.line || 1, 1);
        outTree.appendChild(el);
      }
      if (langSyms.length === 0) {
        outTree.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim)">関数・クラス・レコード定義はまだありません</div>';
      }
      return;
    }

    const modName = state.activePath.replace(/^(src|test)\//, "").replace(/\.gleam$/, "");
    const syms = state.outline?.length ? state.outline : (state.symbolsByModule[modName] || []);
    for (const s of syms) {
      const el = document.createElement("div");
      el.className = "outline-item";
      const ico = s.kind === "type" ? "◆" : s.kind === "constant" ? "π" : "ƒ";
      el.innerHTML = `<span style="color:var(--lucy-pink)">${ico}</span> <strong>${escapeHTML(s.name)}</strong> <span style="color:var(--text-dim);font-size:11px">${escapeHTML(s.type || "")}</span>`;
      el.onclick = () => jumpToLineCol(s.nameSpan?.start?.line || s.span?.start?.line || 1, 1);
      outTree.appendChild(el);
    }
    if (syms.length === 0) {
      outTree.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim)">.gleam / .js / .erl ファイルを開くとシンボル一覧を表示します</div>';
    }
  }

  // ==================== GIT GUI SOURCE CONTROL & COMMIT DIFF STUDIO ====================
  function updateGitStatusBar() {
    const g = state.git || {};
    const stBranch = $("stBranch");
    const stSync = $("stGitSync");
    if (!g.available || !g.isRepo) {
      stBranch.textContent = "🌿 No Git";
      stBranch.title = "クリックして Git リポジトリ初期化 / 管理を開く";
      if (stSync) stSync.classList.add("hidden");
      return;
    }
    const br = g.branch || "HEAD";
    const banner = g.repo?.stateBanner ? ` [${g.repo.stateBanner}]` : "";
    stBranch.textContent = `🌿 ${br}${banner}`;
    stBranch.title = `現在のブランチ: ${br} (クリックしてブランチ管理を開く)`;

    if (stSync) {
      stSync.classList.remove("hidden");
      const ahead = g.repo?.ahead || 0;
      const behind = g.repo?.behind || 0;
      if (g.repo?.upstream) {
        stSync.textContent = `⇄ ↑${ahead} ↓${behind}`;
        stSync.title = `追跡リモート: ${g.repo.upstream} (Push待ち: ${ahead} / Pull待ち: ${behind}) — クリックして同期画面を開く`;
      } else if ((g.remotes || []).length > 0) {
        stSync.textContent = "⇄ Push / Pull";
        stSync.title = "上流ブランチ未設定 — クリックして Push / Pull 同期画面を開く";
      } else {
        stSync.textContent = "🌐 リモート追加";
        stSync.title = "クリックして Git リモート (origin 等) を設定";
      }
    }
  }

  async function refreshGitAndWorkspace(opts = {}) {
    await reloadWorkspaceAndOpenTabsFromDisk();
    if (opts.reloadHistory || (getActiveTab()?.kind === "git" && state.gitSubtab === "history")) {
      await loadGitHistoryData(opts.preferredHash || state.gitSelectedHash);
      const cur = getActiveTab();
      if (cur && cur.kind === "git") renderGitCenterView();
    }
  }

  async function ensureRemoteConfiguredInteractive() {
    const g = state.git || {};
    if ((g.remotes || []).length > 0) return true;
    const url = await askInputModal({
      title: "🌐 Git リモート (origin) の設定",
      label: "まだリモートリポジトリが登録されていません。origin の URL (HTTPS / SSH / ローカルパス) を入力してください:",
      defaultValue: "",
      placeholder: "例: https://github.com/username/my_gleam_app.git",
    });
    if (!url) return false;
    try {
      const res = await api("/api/git/remote", {
        body: { action: "add", name: "origin", url },
      });
      state.git = res.git;
      state.gitLastOpLog = `[git remote add origin ${url}]\n${res.output || "登録完了"}`;
      renderGitPanel();
      if (getActiveTab()?.kind === "git") renderGitCenterView();
      toast("リモート 'origin' を追加しました");
      return true;
    } catch (err) {
      toast("リモート追加エラー: " + err.message);
      return false;
    }
  }

  async function runGitQuickSync(op, extraOpts = {}) {
    const g = state.git || {};
    if (!g.available) {
      toast("システムに Git がインストールされていません");
      return;
    }
    if (!g.isRepo) {
      openGitCenter("repo");
      toast("先に Git リポジトリを初期化または Clone してください");
      return;
    }
    if (!(await ensureRemoteConfiguredInteractive())) return;

    const labelMap = { fetch: "Fetch", pull: "Pull", push: "Push" };
    const label = labelMap[op] || op;
    state.gitBusy = true;
    toast(`Git ${label} を実行中...`);
    try {
      let res;
      if (op === "fetch") {
        res = await api("/api/git/fetch", {
          body: { remote: extraOpts.remote || "", prune: extraOpts.prune !== false },
        });
      } else if (op === "pull") {
        res = await api("/api/git/pull", {
          body: {
            remote: extraOpts.remote || "",
            branch: extraOpts.branch || "",
            rebase: Boolean(extraOpts.rebase),
          },
        });
      } else if (op === "push") {
        res = await api("/api/git/push", {
          body: {
            remote: extraOpts.remote || "",
            branch: extraOpts.branch || "",
            setUpstream: extraOpts.setUpstream !== undefined ? Boolean(extraOpts.setUpstream) : !g.repo?.upstream,
            pushTags: Boolean(extraOpts.pushTags),
            forceWithLease: Boolean(extraOpts.forceWithLease),
          },
        });
      }
      if (res?.git) state.git = res.git;
      if (res?.tree) state.tree = res.tree;
      state.gitLastOpLog = `[git ${op}] (${new Date().toLocaleTimeString()})\n${(res?.output || "✓ 正常に完了しました").trim()}`;
      await refreshGitAndWorkspace({ reloadHistory: true });
      toast(`✓ Git ${label} が完了しました`);
    } catch (err) {
      state.gitLastOpLog = `[git ${op} エラー] (${new Date().toLocaleTimeString()})\n${err.message}`;
      if (getActiveTab()?.kind === "git") renderGitCenterView();
      toast(`✕ Git ${label} 失敗: ${err.message}`);
    } finally {
      state.gitBusy = false;
    }
  }

  async function promptGitCloneModal() {
    const url = await askInputModal({
      title: "📥 Git リポジトリを Clone して開く",
      label: "クローン元の Git リポジトリ URL (またはローカルパス):",
      defaultValue: "",
      placeholder: "例: https://github.com/gleam-lang/example.git",
    });
    if (!url) return;

    let parentDir = "";
    try {
      const startFromIde = state.ideBaseDir || "";
      const pick = await api("/api/desktop/pick-folder", { body: { startDir: startFromIde } });
      if (pick.supported) {
        if (pick.cancelled) return;
        parentDir = pick.path || "";
      } else {
        parentDir = await openInIdeDirectoryPicker({
          title: "📥 Clone 先の親フォルダーを選択 (IDE格納場所から選択)",
          buttonLabel: "この親フォルダーを選択",
          startDir: startFromIde,
        });
        if (!parentDir) return;
      }
    } catch (_) {}

    const repoLeaf = url.replace(/[\\/]+$/, "").split(/[\\/]/).pop().replace(/\.git$/i, "") || "cloned_repo";
    const baseParent = parentDir || state.ideBaseDir || "";
    const suggestedDest = baseParent
      ? `${baseParent.replace(/[\\/]+$/, "")}\\${repoLeaf}`
      : "";

    const destDir = await askInputModal({
      title: "📥 Clone 保存先フォルダーの確認",
      label: "クローン先のディレクトリパス (空欄で現在の親フォルダ配下に自動作成):",
      defaultValue: suggestedDest,
      placeholder: "例: C:\\Projects\\my_gleam_repo",
    });
    if (destDir === null) return;

    toast("Git Clone 実行中...");
    try {
      const data = await api("/api/git/clone", { body: { url, destDir } });
      state.tabs = [];
      state.rightTabs = [];
      state.closedTabsHistory = [];
      state.activePath = "";
      state.secondaryPath = "";
      state.splitOpen = false;
      state.clientDiagnostics = {};
      state.gitLogCommits = null;
      state.gitSelectedHash = "";
      state.gitCommitDetail = null;
      applyFullState(data);
      if (data.defaultFile) await openFile(data.defaultFile);
      toast(`✓ Clone 完了: ${data.workspaceDir}`);
    } catch (err) {
      toast("✕ Clone 失敗: " + err.message);
    }
  }

  async function promptNewBranchModal(startPoint = "") {
    const g = state.git || {};
    const titleSuffix = startPoint ? ` (作成元: ${startPoint.slice(0, 12)})` : "";
    const br = await askInputModal({
      title: `🌿 新規ブランチの作成 / 切替${titleSuffix}`,
      label: "ブランチ名を入力してください:",
      defaultValue: "",
      placeholder: "例: feature/beam-supervisor",
    });
    if (!br) return;
    try {
      const exists = (g.branches || []).includes(br);
      const res = await api("/api/git/checkout", {
        body: { branch: br, create: !exists, startPoint: exists ? "" : startPoint },
      });
      state.gitLastOpLog = `[git checkout ${exists ? "" : "-b "}${br}]\n${res.output || "完了"}`;
      await refreshGitAndWorkspace({ reloadHistory: true });
      toast(exists ? `ブランチ '${br}' に切り替えました` : `新規ブランチ '${br}' を作成して切り替えました`);
    } catch (err) {
      toast("ブランチ操作エラー: " + err.message);
    }
  }

  // ==================== VS CODE MULTI-LANE SVG GIT GRAPH & HELPERS ====================
  const GIT_LANE_COLORS = [
    "#3794ff", // VS Code Blue (main)
    "#4ec9b0", // VS Code Teal
    "#c586c0", // VS Code Purple
    "#dcdcaa", // VS Code Gold
    "#89d185", // VS Code Green
    "#ce9178", // VS Code Coral
  ];

  function gitLaneColor(col) {
    return GIT_LANE_COLORS[Math.abs(col || 0) % GIT_LANE_COLORS.length];
  }

  function splitPathBaseAndDir(relPath) {
    const clean = (relPath || "").replace(/\\/g, "/");
    const idx = clean.lastIndexOf("/");
    if (idx < 0) return { base: clean, dir: "" };
    return { base: clean.slice(idx + 1), dir: clean.slice(0, idx) };
  }

  function authorInitialsAndColor(author) {
    const name = (author || "?").trim();
    const parts = name.split(/\s+/).filter(Boolean);
    const initials = parts.length >= 2
      ? (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
      : name.slice(0, 2).toUpperCase();
    let hash = 0;
    for (let i = 0; i < name.length; i++) {
      hash = ((hash << 5) - hash + name.charCodeAt(i)) | 0;
    }
    const palette = ["#0078d4", "#2b7d6b", "#7a4d8b", "#8f6226", "#3a7846", "#8c4351"];
    return { initials, bg: palette[Math.abs(hash) % palette.length] };
  }

  function renderMiniStatBarsHTML(add = 0, del = 0) {
    const total = (add || 0) + (del || 0);
    if (total === 0) return "";
    const blocks = 5;
    let addBlocks = Math.round(((add || 0) / total) * blocks);
    if (add > 0 && addBlocks === 0) addBlocks = 1;
    if (del > 0 && addBlocks === blocks) addBlocks = blocks - 1;
    const delBlocks = Math.min(blocks - addBlocks, del > 0 ? Math.max(1, blocks - addBlocks) : 0);
    let sq = "";
    for (let i = 0; i < blocks; i++) {
      if (i < addBlocks) sq += '<span class="git-stat-sq add"></span>';
      else if (i < addBlocks + delBlocks) sq += '<span class="git-stat-sq del"></span>';
      else sq += '<span class="git-stat-sq"></span>';
    }
    return `
      <span class="git-mini-stat" title="+${add} 追加 / -${del} 削除">
        ${add > 0 ? `<span class="git-stat-add">+${add}</span>` : ""}
        ${del > 0 ? `<span class="git-stat-del">-${del}</span>` : ""}
        <span class="git-stat-bars">${sq}</span>
      </span>
    `;
  }

  // Computes multi-lane topological branch/merge rails & Bezier curves like VS Code Source Control Graph!
  function computeCommitGraphLanes(commits, hasWorkingRow = false, headFullHash = "") {
    const nodes = [];
    const lanes = [];

    if (hasWorkingRow) {
      if (headFullHash) lanes[0] = headFullHash;
      nodes.push({
        isWorking: true,
        col: 0,
        color: "#e2c08d",
        inCols: [],
        outCols: headFullHash ? [{ col: 0, color: gitLaneColor(0), dashed: true }] : [],
        curvesIn: [],
        curvesOut: [],
        maxCols: 1,
        isHead: false,
        isMerge: false,
      });
    }

    for (const cm of commits) {
      const full = cm.fullHash || cm.hash;
      const parents = cm.parents || [];

      const activeBefore = [];
      for (let c = 0; c < lanes.length; c++) {
        if (lanes[c]) activeBefore.push({ col: c, color: gitLaneColor(c) });
      }

      let col = lanes.indexOf(full);
      if (col === -1) {
        col = lanes.indexOf(null);
        if (col === -1) {
          col = lanes.length;
          lanes.push(full);
        } else {
          lanes[col] = full;
        }
      }

      const curvesIn = [];
      for (let c = 0; c < lanes.length; c++) {
        if (c !== col && lanes[c] === full) {
          curvesIn.push({ fromCol: c, toCol: col, color: gitLaneColor(c) });
          lanes[c] = null;
        }
      }

      const nodeColor = gitLaneColor(col);
      const curvesOut = [];

      if (parents.length === 0) {
        lanes[col] = null;
      } else {
        const p0 = parents[0];
        const existingP0 = lanes.indexOf(p0);
        if (existingP0 !== -1 && existingP0 !== col) {
          curvesOut.push({ fromCol: col, toCol: existingP0, color: nodeColor });
          lanes[col] = null;
        } else {
          lanes[col] = p0;
        }

        for (let pi = 1; pi < parents.length; pi++) {
          const pk = parents[pi];
          let targetCol = lanes.indexOf(pk);
          if (targetCol === -1) {
            targetCol = lanes.indexOf(null);
            if (targetCol === -1) {
              targetCol = lanes.length;
              lanes.push(pk);
            } else {
              lanes[targetCol] = pk;
            }
          }
          curvesOut.push({ fromCol: col, toCol: targetCol, color: gitLaneColor(targetCol) });
        }
      }

      while (lanes.length > 0 && lanes[lanes.length - 1] === null) {
        lanes.pop();
      }

      const activeAfter = [];
      for (let c = 0; c < lanes.length; c++) {
        if (lanes[c]) activeAfter.push({ col: c, color: gitLaneColor(c) });
      }

      const maxCols = Math.min(
        8,
        Math.max(
          col + 1,
          activeBefore.reduce((m, x) => Math.max(m, x.col + 1), 1),
          activeAfter.reduce((m, x) => Math.max(m, x.col + 1), 1),
          curvesOut.reduce((m, x) => Math.max(m, x.toCol + 1), 1)
        )
      );

      const isHead = Boolean(
        (headFullHash && full === headFullHash) ||
        (cm.refs || []).some((r) => r.includes("HEAD"))
      );

      nodes.push({
        isWorking: false,
        commit: cm,
        col: Math.min(col, 7),
        color: nodeColor,
        inCols: activeBefore.filter((x) => x.col < 8),
        outCols: activeAfter.filter((x) => x.col < 8),
        curvesIn: curvesIn.filter((x) => x.fromCol < 8 && x.toCol < 8),
        curvesOut: curvesOut.filter((x) => x.fromCol < 8 && x.toCol < 8),
        maxCols,
        isHead,
        isMerge: parents.length > 1,
      });
    }

    return nodes;
  }

  function renderCommitGraphRowSVG(node, rowH = 30, laneW = 14) {
    const padX = 10;
    const width = Math.max(26, node.maxCols * laneW + padX + 4);
    const midY = rowH / 2;
    const cx = (c) => padX + c * laneW;
    let paths = "";

    // Top-half straight incoming rails (excluding curvesIn which curve into node.col)
    const curvingInSet = new Set(node.curvesIn.map((c) => c.fromCol));
    for (const ic of node.inCols) {
      if (curvingInSet.has(ic.col)) continue;
      const x = cx(ic.col);
      paths += `<line x1="${x}" y1="0" x2="${x}" y2="${midY}" stroke="${ic.color}" stroke-width="2" />`;
    }

    // Converging incoming curves (top -> center)
    for (const cv of node.curvesIn) {
      const x1 = cx(cv.fromCol);
      const x2 = cx(cv.toCol);
      paths += `<path d="M ${x1} 0 C ${x1} ${midY * 0.75}, ${x2} ${midY * 0.45}, ${x2} ${midY}" fill="none" stroke="${cv.color}" stroke-width="2" />`;
    }

    // Bottom-half straight outgoing rails
    for (const oc of node.outCols) {
      // If this lane was newly spawned by curvesOut on this row, curvesOut draws its top-to-bottom curve
      if (node.curvesOut.some((cv) => cv.toCol === oc.col && cv.fromCol !== oc.col) && !node.inCols.some((ic) => ic.col === oc.col)) {
        continue;
      }
      const x = cx(oc.col);
      const dash = oc.dashed ? ' stroke-dasharray="3,2"' : "";
      paths += `<line x1="${x}" y1="${midY}" x2="${x}" y2="${rowH}" stroke="${oc.color}" stroke-width="2"${dash} />`;
    }

    // Diverging / merge outgoing curves (center -> bottom)
    for (const cv of node.curvesOut) {
      const x1 = cx(cv.fromCol);
      const x2 = cx(cv.toCol);
      paths += `<path d="M ${x1} ${midY} C ${x1} ${midY + midY * 0.55}, ${x2} ${midY + midY * 0.25}, ${x2} ${rowH}" fill="none" stroke="${cv.color}" stroke-width="2" />`;
    }

    // Commit Node Circle
    const nx = cx(node.col);
    let circle = "";
    if (node.isWorking) {
      circle = `<circle cx="${nx}" cy="${midY}" r="4.5" fill="var(--bg-panel)" stroke="#e2c08d" stroke-width="2" stroke-dasharray="2,1.5" />`;
    } else if (node.isHead) {
      circle = `
        <circle cx="${nx}" cy="${midY}" r="6" fill="none" stroke="${node.color}" stroke-width="1.6" opacity="0.85" />
        <circle cx="${nx}" cy="${midY}" r="3.4" fill="${node.color}" />
      `;
    } else if (node.isMerge) {
      circle = `
        <circle cx="${nx}" cy="${midY}" r="4.6" fill="var(--bg-panel)" stroke="${node.color}" stroke-width="2" />
        <circle cx="${nx}" cy="${midY}" r="1.9" fill="${node.color}" />
      `;
    } else {
      circle = `<circle cx="${nx}" cy="${midY}" r="3.8" fill="${node.color}" stroke="var(--bg-panel)" stroke-width="1.3" />`;
    }

    return `<svg class="git-side-graph-svg" width="${width}" height="${rowH}" viewBox="0 0 ${width} ${rowH}" aria-hidden="true">${paths}${circle}</svg>`;
  }

  function renderGitPanel() {
    const g = state.git || {};
    syncGitDetailCacheVersion(g);
    const badge = $("gitBadge");
    const count = (g.changes || []).length;
    badge.textContent = String(count);
    badge.classList.toggle("hidden", count === 0);
    updateGitStatusBar();

    const body = $("gitPanelBody");
    if (!body) return;
    const prevScroll = body.scrollTop;

    if (!g.available) {
      body.innerHTML = `
        <div class="debug-banner">システムに <code>git</code> コマンドが見つかりません。Git for Windows をインストール後に再読み込みしてください。</div>
      `;
      return;
    }

    if (!g.isRepo) {
      body.innerHTML = `
        <div class="git-side-card">
          <div style="font-weight:600;color:var(--text-main)">🏛 Git 未初期化のワークスペース</div>
          <div style="color:var(--text-muted);line-height:1.45">このフォルダーはまだ Git リポジトリとして管理されていません。GUI からすぐに初期化または別リポジトリを Clone できます。</div>
          <button class="small-primary-btn" id="btnGitInit">🌿 Git リポジトリを初期化 (git init)</button>
          <button class="small-btn" id="btnGitCloneSide">📥 リポジトリを Clone して開く...</button>
        </div>
      `;
      $("btnGitInit").onclick = async () => {
        try {
          const res = await api("/api/git/init", { body: { defaultBranch: "main" } });
          state.git = res.git;
          state.tree = res.tree;
          renderGitPanel();
          renderFileTree();
          if (getActiveTab()?.kind === "git") renderGitCenterView();
          toast("Git リポジトリを初期化しました (branch: main)");
        } catch (err) {
          toast("初期化エラー: " + err.message);
        }
      };
      $("btnGitCloneSide").onclick = () => promptGitCloneModal();
      return;
    }

    const staged = (g.changes || []).filter((c) => c.staged);
    const unstaged = (g.changes || []).filter((c) => !c.staged);
    const ahead = g.repo?.ahead || 0;
    const behind = g.repo?.behind || 0;
    const primaryRemote = (g.remotes || [])[0];
    const remoteSummary = g.repo?.upstream
      ? `${g.repo.upstream} (↑${ahead} ↓${behind})`
      : primaryRemote
      ? `${primaryRemote.name} (上流未設定)`
      : "リモート未設定 (設定...)";

    const branchOptions = (g.branches || [g.branch || "main"])
      .map((b) => `<option value="${escapeHTML(b)}" ${b === g.branch ? "selected" : ""}>🌿 ${escapeHTML(b)}</option>`)
      .join("");

    const recent = g.recentCommits || [];
    const prevGraphListScroll = $("gitCommitsList")?.scrollTop || state.gitSideScrollTop || 0;

    const changesPaneStyle = state.gitSideSecChangesOpen
      ? `height:${Math.max(64, Math.min(540, state.gitSideChangesHeightPx))}px`
      : "height:auto";

    body.innerHTML = `
      <!-- COLLAPSIBLE TOP REPO & COMMIT BOX (foldable to give maximum height to Commit History Graph!) -->
      <div class="git-vsc-section" style="margin:0;border-top:none">
        <div class="git-vsc-sec-hdr" id="gitSecTopHdr">
          <div class="git-vsc-sec-left">
            <span>${state.gitSideTopOpen ? "▾" : "▸"}</span>
            <span>コミット &amp; 同期 (${escapeHTML(g.branch || "HEAD")})</span>
          </div>
          <span class="git-hash-pill" style="font-size:10px">${escapeHTML(g.repo?.headHash || "init")}</span>
        </div>
        <div class="git-side-top-wrap ${state.gitSideTopOpen ? "" : "hidden"}">
          <div class="git-side-card">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:6px">
              <strong style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="${escapeHTML(g.repo?.rootDir || "")}">🏛 ${escapeHTML(g.repo?.name || state.config.name || "repo")}</strong>
              <span id="gitSideRemoteLink" style="color:var(--info-blue);font-size:11px;cursor:pointer;overflow:hidden;text-overflow:ellipsis;white-space:nowrap" title="クリックしてリモート設定を開く">🌐 ${escapeHTML(remoteSummary)}</span>
            </div>
            ${g.repo?.stateBanner ? `<div style="color:var(--warn-amber);font-weight:600">⚠ ${escapeHTML(g.repo.stateBanner)}</div>` : ""}
            <div style="display:flex;gap:4px;align-items:center">
              <select id="gitBranchQuickSelect" class="ide-select" style="flex:1;min-width:0" title="ブランチを切り替え">${branchOptions}</select>
              <button class="small-btn" id="btnNewBranch" title="新規ブランチを作成">+ 新規</button>
              <button class="mini-btn" id="btnManageBranchesSide" title="ブランチ管理・マージ画面を開く">⚙</button>
            </div>
            <div class="git-sync-row">
              <button class="git-sync-btn" id="btnSidePull" title="リモートから変更を取得して統合 (git pull)">⬇ Pull${behind > 0 ? ` (${behind})` : ""}</button>
              <button class="git-sync-btn ${ahead > 0 ? "primary" : ""}" id="btnSidePush" title="ローカルコミットをリモートへ送信 (git push)">⬆ Push${ahead > 0 ? ` (${ahead})` : ""}</button>
              <button class="git-sync-btn" id="btnSideFetch" title="リモートの最新ブランチ情報を取得 (git fetch)">↻ Fetch</button>
            </div>
            <textarea id="gitCommitMsg" class="ide-input" rows="2" placeholder="コミットメッセージを入力 (Ctrl+Enter でコミット)..."></textarea>
            <div style="display:flex;justify-content:space-between;align-items:center">
              <label style="display:flex;align-items:center;gap:5px;font-size:11px;color:var(--text-muted);cursor:pointer">
                <input type="checkbox" id="chkGitAmend" />
                <span>Amend (直前修正)</span>
              </label>
              <button class="mini-btn" id="btnQuickStash" title="作業変更を一時退避 (git stash)">📦 Stash</button>
            </div>
            <div class="git-sync-row">
              <button class="git-sync-btn primary" id="btnGitCommit">✓ コミット</button>
              <button class="git-sync-btn" id="btnGitCommitAndPush" title="コミットして続けてリモートへ Push">⬆ Commit &amp; Push</button>
            </div>
            <button class="small-btn" id="btnOpenGitStudioFull" style="width:100%;justify-content:center;border-color:var(--accent)">
              📜 中央画面で大きな履歴グラフ &amp; 差分を開く
            </button>
          </div>
        </div>
      </div>

      <!-- RESIZABLE PANE 1: CHANGES -->
      <div class="git-side-pane-changes" id="gitSideChangesPane" style="${changesPaneStyle}">
        <div class="git-vsc-sec-hdr" id="gitSecChangesHdr">
          <div class="git-vsc-sec-left">
            <span>${state.gitSideSecChangesOpen ? "▾" : "▸"}</span>
            <span>変更 (CHANGES)</span>
            <span class="git-vsc-count">${count}</span>
          </div>
          <div style="display:flex;gap:3px" onclick="event.stopPropagation()">
            ${count > 0 ? `<button class="mini-btn" id="btnInspectWorkingDiff" title="未コミット変更の比較差分を開く">◫</button>` : ""}
            <button class="mini-btn" id="btnStageAll" title="すべての変更をステージ (+)">+</button>
            ${staged.length > 0 ? `<button class="mini-btn" id="btnUnstageAll" title="すべてアンステージ (−)">−</button>` : ""}
          </div>
        </div>
        <div id="gitSecChangesBody" class="git-side-scroll-area ${state.gitSideSecChangesOpen ? "" : "hidden"}">
          ${staged.length > 0 ? `<div style="font-size:10.5px;font-weight:700;color:var(--text-muted);padding:3px 6px 1px">ステージ済みの変更 (${staged.length})</div>` : ""}
          <div id="gitStagedList"></div>
          ${staged.length > 0 || unstaged.length > 0 ? `<div style="font-size:10.5px;font-weight:700;color:var(--text-muted);padding:4px 6px 1px">変更・未追跡 (${unstaged.length})</div>` : ""}
          <div id="gitUnstagedList"></div>
          ${count === 0 ? `<div style="font-size:11px;color:var(--text-dim);padding:4px 8px">✓ 作業ツリーはクリーンです</div>` : ""}
          ${(g.stashes || []).length > 0 ? `
            <div class="git-side-card" style="padding:5px 7px;margin-top:5px">
              <div style="display:flex;justify-content:space-between;align-items:center">
                <span style="font-size:10.5px;font-weight:700;color:var(--text-muted)">📦 STASH (${g.stashes.length})</span>
                <div style="display:flex;gap:4px">
                  <button class="mini-btn" id="btnPopLatestStash">Pop</button>
                  <button class="mini-btn" id="btnOpenStashTab">一覧</button>
                </div>
              </div>
            </div>
          ` : ""}
        </div>
      </div>

      <!-- DRAGGABLE SASH BETWEEN CHANGES AND COMMIT HISTORY GRAPH IN SIDEBAR -->
      <div class="git-sash-h ${state.gitSideSecChangesOpen && state.gitSideSecGraphOpen ? "" : "hidden"}" id="gitSideSplitResizer" title="ドラッグして「変更」と「変更履歴グラフ」の高さ比率を自由に調整（ダブルクリックで標準高さ）"></div>

      <!-- RESIZABLE PANE 2: SOURCE CONTROL GRAPH (COMMIT HISTORY) -->
      <div class="git-side-pane-graph" id="gitSideGraphPane">
        <div class="git-vsc-sec-hdr" id="gitSecGraphHdr">
          <div class="git-vsc-sec-left">
            <span>${state.gitSideSecGraphOpen ? "▾" : "▸"}</span>
            <span>グラフ — 変更履歴 (GRAPH)</span>
            <span class="git-vsc-count">${recent.length}</span>
          </div>
          <div style="display:flex;gap:3px" onclick="event.stopPropagation()">
            <button class="mini-btn" id="btnSideMaxGraph" title="上のセクションを折りたたんでサイドバー履歴グラフを広く表示">⇕ 広く表示</button>
            <button class="mini-btn" id="btnMoreHistory" title="中央画面で大きな履歴グラフ & 左右比較差分を開く">⤢ 中央で開く</button>
          </div>
        </div>
        <div id="gitCommitsList" class="git-side-scroll-area ${state.gitSideSecGraphOpen ? "" : "hidden"}"></div>
      </div>
    `;

    $("gitSecTopHdr").onclick = () => {
      state.gitSideTopOpen = !state.gitSideTopOpen;
      localStorage.setItem("gleam_ide_git_side_top", state.gitSideTopOpen ? "1" : "0");
      renderGitPanel();
    };
    $("gitSecChangesHdr").onclick = () => {
      state.gitSideSecChangesOpen = !state.gitSideSecChangesOpen;
      renderGitPanel();
    };
    $("gitSecGraphHdr").onclick = () => {
      state.gitSideSecGraphOpen = !state.gitSideSecGraphOpen;
      renderGitPanel();
    };
    $("btnSideMaxGraph").onclick = () => {
      const expandOnlyGraph = state.gitSideTopOpen || state.gitSideSecChangesOpen;
      state.gitSideTopOpen = !expandOnlyGraph;
      state.gitSideSecChangesOpen = !expandOnlyGraph;
      state.gitSideSecGraphOpen = true;
      localStorage.setItem("gleam_ide_git_side_top", state.gitSideTopOpen ? "1" : "0");
      renderGitPanel();
    };

    const sideSash = $("gitSideSplitResizer");
    const sideChangesPane = $("gitSideChangesPane");
    if (sideSash && sideChangesPane) {
      let startY = 0;
      let startH = 165;
      let maxH = 420;
      bindPointerSash(sideSash, {
        getAxis: () => "row",
        onStart: (e) => {
          startY = e.clientY;
          startH = sideChangesPane.getBoundingClientRect().height;
          maxH = Math.max(120, body.getBoundingClientRect().height - 110);
        },
        onDrag: (ev) => {
          const nextH = Math.max(58, Math.min(maxH, startH + (ev.clientY - startY)));
          state.gitSideChangesHeightPx = Math.round(nextH);
          sideChangesPane.style.height = state.gitSideChangesHeightPx + "px";
          localStorage.setItem("gleam_ide_git_side_ch_h", String(state.gitSideChangesHeightPx));
        },
        onDoubleClick: () => {
          state.gitSideChangesHeightPx = 165;
          sideChangesPane.style.height = "165px";
          localStorage.setItem("gleam_ide_git_side_ch_h", "165");
        },
      });
    }

    $("gitSideRemoteLink").onclick = () => openGitCenter("remotes");
    $("btnManageBranchesSide").onclick = () => openGitCenter("branches");
    $("btnOpenGitStudioFull").onclick = () => openGitCenter("history");
    $("btnMoreHistory").onclick = () => openGitCenter("history");
    $("btnNewBranch").onclick = () => promptNewBranchModal("");
    $("btnSidePull").onclick = () => runGitQuickSync("pull");
    $("btnSidePush").onclick = () => runGitQuickSync("push");
    $("btnSideFetch").onclick = () => runGitQuickSync("fetch");

    $("gitBranchQuickSelect").onchange = async (e) => {
      const targetBr = e.target.value;
      if (!targetBr || targetBr === g.branch) return;
      try {
        await api("/api/git/checkout", { body: { branch: targetBr, create: false } });
        await refreshGitAndWorkspace({ reloadHistory: true });
        toast(`ブランチ '${targetBr}' に切り替えました`);
      } catch (err) {
        e.target.value = g.branch;
        toast("ブランチ切替失敗: " + err.message);
      }
    };

    $("btnStageAll").onclick = async () => {
      try {
        const res = await api("/api/git/stage", { body: { all: true } });
        state.git = res.git;
        state.tree = res.tree;
        renderGitPanel();
        renderFileTree();
      } catch (err) {
        toast("ステージ失敗: " + err.message);
      }
    };

    const btnUnstageAll = $("btnUnstageAll");
    if (btnUnstageAll) {
      btnUnstageAll.onclick = async () => {
        try {
          const res = await api("/api/git/unstage", { body: { all: true } });
          state.git = res.git;
          state.tree = res.tree;
          renderGitPanel();
          renderFileTree();
        } catch (err) {
          toast("アンステージ失敗: " + err.message);
        }
      };
    }

    const btnInspectWorking = $("btnInspectWorkingDiff");
    if (btnInspectWorking) {
      btnInspectWorking.onclick = () => openGitCenter("history", "__working__");
    }

    $("btnQuickStash").onclick = async () => {
      if (count === 0) {
        toast("退避する変更がありません");
        return;
      }
      const msg = await askInputModal({
        title: "📦 作業変更の一時退避 (git stash)",
        label: "Stash メモ (空欄可 — 未追跡ファイルも一緒に退避します):",
        defaultValue: "",
        placeholder: "例: WIP: リファクタリング途中の変更",
      });
      if (msg === null) return;
      try {
        await api("/api/git/stash", {
          body: { action: "push", message: msg, includeUntracked: true },
        });
        await refreshGitAndWorkspace({ reloadHistory: true });
        toast("変更を Stash に退避しました");
      } catch (err) {
        toast("Stash 失敗: " + err.message);
      }
    };

    const btnPopStash = $("btnPopLatestStash");
    if (btnPopStash) {
      btnPopStash.onclick = async () => {
        try {
          await api("/api/git/stash", { body: { action: "pop", ref: "stash@{0}" } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          toast("最新の Stash を復元しました");
        } catch (err) {
          toast("Stash 復元失敗: " + err.message);
        }
      };
    }
    const btnOpenStashTab = $("btnOpenStashTab");
    if (btnOpenStashTab) btnOpenStashTab.onclick = () => openGitCenter("repo");

    const doCommitFlow = async (alsoPush) => {
      const msg = $("gitCommitMsg").value.trim();
      const amend = $("chkGitAmend").checked;
      if (!msg) {
        toast("コミットメッセージを入力してください");
        $("gitCommitMsg").focus();
        return;
      }
      try {
        if (staged.length === 0 && unstaged.length > 0) {
          await api("/api/git/stage", { body: { all: true } });
        }
        const res = await api("/api/git/commit", { body: { message: msg, amend } });
        state.git = res.git;
        state.tree = res.tree;
        state.gitLastOpLog = `[git commit${amend ? " --amend" : ""}]\n${res.output || ""}`;
        $("gitCommitMsg").value = "";
        $("chkGitAmend").checked = false;
        renderGitPanel();
        renderFileTree();
        toast(amend ? "直前のコミットを修正 (Amend) しました" : "✓ コミットしました");
        if (alsoPush) {
          await runGitQuickSync("push");
        } else if (getActiveTab()?.kind === "git") {
          await loadGitHistoryData("");
          renderGitCenterView();
        }
      } catch (err) {
        toast("コミット失敗: " + err.message);
      }
    };

    $("btnGitCommit").onclick = () => doCommitFlow(false);
    $("btnGitCommitAndPush").onclick = () => doCommitFlow(true);
    $("gitCommitMsg").onkeydown = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
        e.preventDefault();
        doCommitFlow(false);
      }
    };

    // VS Code-style file rows (capped at 80 DOM items per list so large working trees render in <2ms!)
    const MAX_SIDE_CHANGE_ROWS = 80;
    const stList = $("gitStagedList");
    for (const c of staged.slice(0, MAX_SIDE_CHANGE_ROWS)) {
      const stKey = (c.status || "M")[0];
      const { base, dir } = splitPathBaseAndDir(c.path);
      const row = document.createElement("div");
      row.className = "git-change-row";
      row.innerHTML = `
        <div class="git-change-left" title="クリックして差分を表示: ${escapeHTML(c.oldPath ? `${c.oldPath} → ${c.path}` : c.path)}">
          <span>${fileIcon(base, false, false)}</span>
          <span class="git-file-base">${escapeHTML(base)}</span>
          ${dir ? `<span class="git-file-dir">${escapeHTML(dir)}</span>` : ""}
        </div>
        <div class="git-change-actions">
          ${c.status !== "D" ? `<button class="mini-btn c-open" title="ファイルを開く">📄</button>` : ""}
          <button class="mini-btn c-unstage" title="アンステージ (−)">−</button>
          <span class="git-status-badge st-${escapeHTML(stKey)}">${escapeHTML(c.status)}</span>
        </div>
      `;
      row.querySelector(".git-change-left").onclick = () => showGitDiff(c.path, true);
      const openBtn = row.querySelector(".c-open");
      if (openBtn) openBtn.onclick = () => openFile(c.path);
      row.querySelector(".c-unstage").onclick = async () => {
        c.staged = false;
        renderGitPanel();
        try {
          const res = await api("/api/git/unstage", { body: { path: c.path } });
          state.git = res.git;
          state.tree = res.tree;
          renderGitPanel();
          renderFileTree();
        } catch (err) {
          toast("アンステージ失敗: " + err.message);
          refreshFileTree();
        }
      };
      stList.appendChild(row);
    }
    if (staged.length > MAX_SIDE_CHANGE_ROWS) {
      const more = document.createElement("div");
      more.style.cssText = "font-size:11px;color:var(--info-blue);padding:4px 8px;cursor:pointer";
      more.textContent = `他 ${staged.length - MAX_SIDE_CHANGE_ROWS} 件のステージ済みファイル (クリックで一覧表示)...`;
      more.onclick = () => openGitCenter("history", "__working__");
      stList.appendChild(more);
    }

    const unList = $("gitUnstagedList");
    for (const c of unstaged.slice(0, MAX_SIDE_CHANGE_ROWS)) {
      const stKey = (c.status || "M")[0];
      const { base, dir } = splitPathBaseAndDir(c.path);
      const row = document.createElement("div");
      row.className = "git-change-row";
      row.innerHTML = `
        <div class="git-change-left" title="クリックして差分を表示: ${escapeHTML(c.path)}">
          <span>${fileIcon(base, false, false)}</span>
          <span class="git-file-base">${escapeHTML(base)}</span>
          ${dir ? `<span class="git-file-dir">${escapeHTML(dir)}</span>` : ""}
        </div>
        <div class="git-change-actions">
          ${c.status !== "D" ? `<button class="mini-btn c-open" title="ファイルを開く">📄</button>` : ""}
          <button class="mini-btn c-discard" title="変更を破棄">↺</button>
          <button class="mini-btn c-stage" title="ステージ (+)">+</button>
          <span class="git-status-badge st-${escapeHTML(stKey)}">${escapeHTML(c.status)}</span>
        </div>
      `;
      row.querySelector(".git-change-left").onclick = () => showGitDiff(c.path, false);
      const openBtn = row.querySelector(".c-open");
      if (openBtn) openBtn.onclick = () => openFile(c.path);
      row.querySelector(".c-discard").onclick = async () => {
        const isUntracked = c.status === "U";
        const ok = await askConfirmModal({
          title: "変更の破棄",
          message: isUntracked
            ? `未追跡ファイル '${c.path}' をディスクから削除しますか？この操作は取り消せません。`
            : `'${c.path}' の未コミット変更をすべて破棄し、HEAD の状態に戻しますか？`,
          okLabel: "変更を破棄",
          danger: true,
        });
        if (!ok) return;
        try {
          await api("/api/git/discard", { body: { path: c.path, untracked: isUntracked } });
          if (isUntracked) closeTab(c.path, true);
          await refreshGitAndWorkspace({ reloadHistory: true });
          toast(`'${c.path}' の変更を破棄しました`);
        } catch (err) {
          toast("破棄失敗: " + err.message);
        }
      };
      row.querySelector(".c-stage").onclick = async () => {
        c.staged = true;
        renderGitPanel();
        try {
          const res = await api("/api/git/stage", { body: { path: c.path } });
          state.git = res.git;
          state.tree = res.tree;
          renderGitPanel();
          renderFileTree();
        } catch (err) {
          toast("ステージ失敗: " + err.message);
          refreshFileTree();
        }
      };
      unList.appendChild(row);
    }
    if (unstaged.length > MAX_SIDE_CHANGE_ROWS) {
      const more = document.createElement("div");
      more.style.cssText = "font-size:11px;color:var(--info-blue);padding:4px 8px;cursor:pointer";
      more.textContent = `他 ${unstaged.length - MAX_SIDE_CHANGE_ROWS} 件の未ステージファイル (クリックで一覧表示)...`;
      more.onclick = () => openGitCenter("history", "__working__");
      unList.appendChild(more);
    }

    // VS Code Source Control Graph right inside the Left Sidebar (with SVG branch rails & expandable changed files!)
    const cmList = $("gitCommitsList");
    if (recent.length === 0) {
      cmList.innerHTML = '<div style="font-size:11px;color:var(--text-dim);padding:4px 8px">(まだコミットがありません)</div>';
    } else {
      const sideGraphNodes = computeCommitGraphLanes(recent, false, g.repo?.headFullHash || "");
      for (const node of sideGraphNodes) {
        const cm = node.commit;
        const targetHash = cm.fullHash || cm.hash;
        const isSel = state.gitSelectedHash && (state.gitSelectedHash === cm.fullHash || state.gitSelectedHash === cm.hash);
        const isExpanded = state.gitSideExpandedHash === targetHash;

        const wrap = document.createElement("div");
        wrap.className = "git-side-graph-item";

        const firstRef = (cm.refs || [])[0] || "";
        const refPill = firstRef ? renderRefBadgeHTML(firstRef) : "";

        const row = document.createElement("div");
        row.className = "git-side-graph-row" + (isSel ? " selected" : "");
        row.dataset.commitId = targetHash;
        row.title = `[${cm.hash}] ${cm.subject}\n作成者: ${cm.author} (${cm.shortDate || cm.date})\nクリックで変更ファイル一覧とコード差分を表示`;
        row.innerHTML = `
          ${renderCommitGraphRowSVG(node, 28, 11)}
          <div class="git-side-graph-main">
            ${refPill}
            <span class="git-side-graph-subj">${escapeHTML(cm.subject)}</span>
          </div>
          <span class="git-side-graph-author">${escapeHTML(cm.author || "")}</span>
        `;

        row.onclick = async () => {
          const alreadyHistoryOpen = getActiveTab()?.kind === "git" && state.gitSubtab === "history";
          if (state.gitSideExpandedHash === targetHash) {
            state.gitSideExpandedHash = "";
            state.gitSideExpandedFiles = null;
          } else {
            state.gitSideExpandedHash = targetHash;
            try {
              const det = await fetchGitCommitDetailCached(targetHash);
              state.gitSideExpandedFiles = det?.files || [];
              state.gitSelectedHash = targetHash;
              if (det) state.gitCommitDetail = det;
            } catch (_) {
              state.gitSideExpandedFiles = [];
            }
          }
          renderGitPanel();
          if (alreadyHistoryOpen && $("gitGraphTbody")) {
            await selectGitCommitFast(targetHash, { scrollActiveIntoView: true });
          } else {
            await openGitCenter("history", targetHash);
          }
        };
        wrap.appendChild(row);

        // VS Code style inline expanded changed files under the clicked commit in sidebar!
        if (isExpanded && Array.isArray(state.gitSideExpandedFiles)) {
          const filesBox = document.createElement("div");
          filesBox.className = "git-side-expanded-files";
          if (state.gitSideExpandedFiles.length === 0) {
            filesBox.innerHTML = '<div style="font-size:11px;color:var(--text-dim);padding:2px 4px">(ファイル変更なし)</div>';
          } else {
            for (const f of state.gitSideExpandedFiles.slice(0, 60)) {
              const stKey = (f.status || "M")[0];
              const { base, dir } = splitPathBaseAndDir(f.path);
              const fRow = document.createElement("div");
              fRow.className = "git-change-row";
              fRow.style.cursor = "pointer";
              fRow.innerHTML = `
                <div class="git-change-left">
                  <span>${fileIcon(base, false, false)}</span>
                  <span class="git-file-base" style="font-size:11.5px">${escapeHTML(base)}</span>
                  ${dir ? `<span class="git-file-dir">${escapeHTML(dir)}</span>` : ""}
                </div>
                <span class="git-status-badge st-${escapeHTML(stKey)}">${escapeHTML(f.status || "M")}</span>
              `;
              fRow.onclick = async (e) => {
                e.stopPropagation();
                await openGitCenter("history", targetHash, { filterFile: f.path, singleFile: true });
              };
              filesBox.appendChild(fRow);
            }
            if (state.gitSideExpandedFiles.length > 60) {
              const more = document.createElement("div");
              more.style.cssText = "font-size:11px;color:var(--info-blue);padding:3px 6px;cursor:pointer";
              more.textContent = `他 ${state.gitSideExpandedFiles.length - 60} 件のファイル...`;
              more.onclick = (e) => {
                e.stopPropagation();
                openGitCenter("history", targetHash);
              };
              filesBox.appendChild(more);
            }
          }
          wrap.appendChild(filesBox);
        }

        cmList.appendChild(wrap);
      }
    }

    if (prevGraphListScroll > 0) {
      cmList.scrollTop = prevGraphListScroll;
    }
    cmList.addEventListener("scroll", () => {
      state.gitSideScrollTop = cmList.scrollTop;
    }, { passive: true });
    if (prevScroll > 0) {
      body.scrollTop = prevScroll;
    }
  }

  async function showGitDiff(path, staged) {
    const filterKey = staged ? `${path} (ステージ済み)` : path;
    await openGitCenter("history", "__working__", { filterFile: filterKey, singleFile: true });
  }

  async function showHistoricalFileSnapshot(commitHash, filePath) {
    if (isNonTextBinaryPath(filePath)) {
      toast("バイナリファイルはテキスト全文プレビューの対象外です（エディタの Hex ビューで参照可能）");
      return;
    }
    try {
      const res = await api(`/api/git/file-at?hash=${encodeURIComponent(commitHash)}&path=${encodeURIComponent(filePath)}`);
      const shortHash = commitHash.slice(0, 8);
      state.gitSnapshotPreview = {
        hash: shortHash,
        fullHash: commitHash,
        path: filePath,
        content: res.content || "",
      };
      if ($("gitDiffScrollPane") && $("gitCommitSidebarPane")) {
        renderGitCommitInspectorOnly(state.git);
      } else {
        renderGitCenterView();
      }
      requestAnimationFrame(() => {
        const snapEl = $("gitSnapshotCard");
        if (snapEl) snapEl.scrollIntoView({ behavior: "smooth", block: "nearest" });
      });
    } catch (err) {
      toast("コミット時点のファイル取得に失敗: " + err.message);
    }
  }

  // ==================== CENTER GIT STUDIO (COMMIT HISTORY, SIDE-BY-SIDE CODE DIFF, BRANCHES, REMOTES, REPO) ====================
  async function openGitCenter(subtab = "", selectCommitHash = "", opts = {}) {
    saveCurrentTabScroll();
    syncGitDetailCacheVersion(state.git);
    if (subtab) state.gitSubtab = subtab;
    if (selectCommitHash) {
      state.gitSelectedHash = selectCommitHash;
      state.gitFilterFile = opts.filterFile || "";
      state.gitSingleFileDiff = true;
      state.gitSnapshotPreview = null;
    } else if (opts.filterFile !== undefined) {
      state.gitFilterFile = opts.filterFile;
      state.gitSingleFileDiff = true;
    }

    let tab = state.tabs.find((t) => t.kind === "git");
    if (!tab) {
      tab = { kind: "git", path: "git:center" };
      state.tabs.push(tab);
    }
    state.activePath = "git:center";
    $("stLang").textContent = "Git Source Control";
    $("stCursor").textContent = state.git?.branch ? `Branch: ${state.git.branch}` : "Git";

    // Seed graph & commit detail from in-memory caches so tab switching renders in 0ms without blocking!
    if (!state.gitLogCommits && state.git?.recentCommits?.length) {
      state.gitLogCommits = state.git.recentCommits;
    }
    const desired = selectCommitHash || state.gitSelectedHash || (state.gitLogCommits?.[0]?.fullHash || state.gitLogCommits?.[0]?.hash || "");
    if (desired && desired !== "__working__" && gitCommitDetailCache.has(desired)) {
      state.gitSelectedHash = desired;
      state.gitCommitDetail = gitCommitDetailCache.get(desired);
    }

    updateWorkspaceSurface(tab);
    renderTabs();
    renderGitCenterBreadcrumbs();

    // Refresh latest git status (coalesced in backend) then load history & single-file diff sequentially without process bursts
    const targetPick = selectCommitHash || state.gitSelectedHash;
    try {
      const freshGit = await api("/api/git/status");
      state.git = freshGit;
      syncGitDetailCacheVersion(freshGit);
      renderGitPanel();
    } catch (_) {}
    if (state.git?.isRepo && state.gitSubtab === "history") {
      await loadGitHistoryData(targetPick);
    }

    if (state.activePath === "git:center") {
      renderGitCenterView();
      renderGitCenterBreadcrumbs();
    }
  }

  function renderGitCenterBreadcrumbs() {
    const bc = $("breadcrumbs");
    if (!bc) return;
    const subLabels = {
      history: "📜 変更履歴 & コード変更差分",
      branches: "🌿 ブランチ管理",
      remotes: "🌐 リモート & Push / Pull",
      repo: "🏛 レポジトリ・Stash・タグ",
    };
    const repoName = state.git?.repo?.name || state.config.name || "Workspace";
    const parts = ["Git ソース管理", repoName, subLabels[state.gitSubtab] || "管理"];
    bc.innerHTML = parts.map((p) => `<span>${escapeHTML(p)}</span>`).join('<span style="opacity:0.45">›</span>');
    $("quickFixBar").classList.add("hidden");
  }

  // Instant 0ms working-tree summary builder: ZERO parallel /api/git/diff storm!
  // Only the single active file's diff is loaded on demand when selected.
  function buildWorkingTreePseudoCommit() {
    const g = state.git || {};
    const changes = g.changes || [];
    const files = changes.map((ch) => ({
      path: ch.staged ? `${ch.path} (ステージ済み)` : ch.path,
      rawPath: ch.path,
      oldPath: ch.oldPath || "",
      staged: Boolean(ch.staged),
      status: ch.status === "U" ? "A" : (ch.status || "M")[0],
      additions: 0,
      deletions: 0,
      binary: isNonTextBinaryPath(ch.path),
      patch: "",
    }));

    return {
      isWorkingTree: true,
      hash: "WORKING",
      fullHash: "__working__",
      parents: g.repo?.headHash ? [g.repo.headHash] : [],
      author: g.repo?.userName || "Working Tree",
      email: g.repo?.userEmail || "",
      date: "現在 (未コミット)",
      iso: "ステージ済み + 作業ツリーの未コミット変更",
      subject: `📝 現在の未コミット変更 (${g.totalChanges || changes.length} 件)`,
      body: "左のファイル一覧からファイルを選択すると、そのファイルの変更差分を高速表示します。",
      totalAdditions: 0,
      totalDeletions: 0,
      files,
    };
  }

  async function loadGitHistoryData(preferredHash = "") {
    const g = state.git || {};
    syncGitDetailCacheVersion(g);
    if (!g.isRepo) {
      state.gitLogCommits = [];
      state.gitCommitDetail = null;
      return;
    }

    try {
      const refParam = state.gitLogRef || "--all";
      const q = `/api/git/log?ref=${encodeURIComponent(refParam)}&search=${encodeURIComponent(state.gitLogSearch || "")}&limit=60`;
      const logRes = await api(q);
      const commits = logRes.commits || [];
      state.gitLogCommits = commits;

      let pick = preferredHash || state.gitSelectedHash;
      if (pick === "__working__") {
        state.gitSelectedHash = "__working__";
        state.gitCommitDetail = buildWorkingTreePseudoCommit();
        await selectAndLoadSingleCommitFileDiff(state.gitCommitDetail, state.gitFilterFile);
        return;
      }

      if (pick) {
        const match = commits.find((c) => c.fullHash === pick || c.hash === pick || (c.fullHash && c.fullHash.startsWith(pick)));
        if (match) pick = match.fullHash || match.hash;
      }
      if (!pick && commits.length > 0) {
        pick = commits[0].fullHash || commits[0].hash;
      }

      if (!pick) {
        if ((g.changes || []).length > 0) {
          state.gitSelectedHash = "__working__";
          state.gitCommitDetail = buildWorkingTreePseudoCommit();
          await selectAndLoadSingleCommitFileDiff(state.gitCommitDetail, state.gitFilterFile);
        } else {
          state.gitSelectedHash = "";
          state.gitCommitDetail = null;
        }
        return;
      }

      state.gitSelectedHash = pick;
      state.gitCommitDetail = await fetchGitCommitDetailCached(pick);
      await selectAndLoadSingleCommitFileDiff(state.gitCommitDetail, state.gitFilterFile);
    } catch (err) {
      toast("Git 履歴の取得エラー: " + err.message);
    }
  }

  // O(1) commit selection inside the SVG Git Graph: zero /api/git/log re-fetch, zero multi-file DOM flood!
  async function selectGitCommitFast(targetHash, opts = {}) {
    const g = state.git || {};
    syncGitDetailCacheVersion(g);
    const commits = state.gitLogCommits || g.recentCommits || [];
    let resolved = targetHash;
    if (resolved && resolved !== "__working__") {
      const match = commits.find(
        (c) => c.fullHash === resolved || c.hash === resolved || (c.fullHash && c.fullHash.startsWith(resolved))
      );
      if (match) resolved = match.fullHash || match.hash;
    }
    if (!resolved) return;

    const graphScroll = $("gitGraphScroll");
    if (graphScroll) state.gitGraphScrollTop = graphScroll.scrollTop;

    const prevFilter = opts.keepFilter ? state.gitFilterFile : "";
    state.gitSelectedHash = resolved;
    state.gitSnapshotPreview = null;

    // 1. Immediately update active highlight on SVG Graph table rows & sidebar in 0ms!
    const tbody = $("gitGraphTbody");
    let activeRow = null;
    if (tbody) {
      for (const row of tbody.children) {
        const cid = row.dataset?.commitId || "";
        const sh = row.dataset?.shortHash || "";
        const isAct = cid === resolved || (sh && sh === resolved);
        row.classList.toggle("active", isAct);
        if (isAct) activeRow = row;
      }
      if (opts.scrollActiveIntoView && activeRow) {
        activeRow.scrollIntoView({ block: "nearest" });
      }
    }
    const btnWorking = $("btnShowWorkingChanges");
    if (btnWorking) {
      btnWorking.classList.toggle("active", resolved === "__working__");
    }
    const sideList = $("gitCommitsList");
    if (sideList) {
      sideList.querySelectorAll(".git-side-graph-row").forEach((r) => {
        r.classList.toggle("selected", r.dataset.commitId === resolved);
      });
    }

    const rerenderInspector = () => {
      if ($("gitCommitSidebarPane") && $("gitDiffScrollPane")) {
        renderGitCommitInspectorOnly(g);
      } else {
        renderGitCenterView(opts);
      }
    };

    if (gitShowAbort) gitShowAbort.abort();
    if (resolved === "__working__") {
      state.gitCommitDetail = buildWorkingTreePseudoCommit();
      await selectAndLoadSingleCommitFileDiff(state.gitCommitDetail, prevFilter, rerenderInspector);
      return;
    }

    // 2. If commit summary is already cached in memory, switch immediately and load only the 1 selected file diff!
    if (gitCommitDetailCache.has(resolved)) {
      state.gitCommitDetail = gitCommitDetailCache.get(resolved);
      await selectAndLoadSingleCommitFileDiff(state.gitCommitDetail, prevFilter, rerenderInspector);
      return;
    }

    // 3. Otherwise fetch lightweight commit summary (?summary=1) with AbortController cancellation
    gitShowAbort = new AbortController();
    const sig = gitShowAbort.signal;
    try {
      const detail = await fetchGitCommitDetailCached(resolved, sig);
      if (sig.aborted || state.gitSelectedHash !== resolved) return;
      state.gitCommitDetail = detail;
      await selectAndLoadSingleCommitFileDiff(detail, prevFilter, rerenderInspector);
    } catch (err) {
      if (err && err.name === "AbortError") return;
      toast("コミット詳細の取得エラー: " + err.message);
    }
  }

  function parseUnifiedDiffHunks(patchText) {
    if (!patchText) return [];
    const lines = patchText.replace(/\r\n/g, "\n").split("\n");
    const hunks = [];
    let current = null;
    let oldLn = 0;
    let newLn = 0;

    for (const line of lines) {
      if (line.startsWith("@@")) {
        const m = line.match(/^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@(.*)$/);
        oldLn = m ? parseInt(m[1], 10) : 1;
        newLn = m ? parseInt(m[2], 10) : 1;
        current = { header: line, rows: [] };
        hunks.push(current);
        continue;
      }
      if (!current) continue;
      if (line.startsWith("\\ No newline at end of file")) continue;
      if (line === "" && lines[lines.length - 1] === line) continue;

      const prefix = line[0];
      const text = line.slice(1);
      if (prefix === "+") {
        current.rows.push({ type: "add", oldLn: null, newLn: newLn++, text });
      } else if (prefix === "-") {
        current.rows.push({ type: "del", oldLn: oldLn++, newLn: null, text });
      } else if (prefix === " ") {
        current.rows.push({ type: "ctx", oldLn: oldLn++, newLn: newLn++, text });
      }
    }
    return hunks;
  }

  function fileExtFromPath(p) {
    const clean = (p || "").replace(/\s*\(ステージ済み\)$/, "").toLowerCase();
    const dot = clean.lastIndexOf(".");
    return dot >= 0 ? clean.slice(dot) : ".gleam";
  }

  // Highlights the exact changed middle span on paired 1-to-1 modified lines (VS Code Diff Editor intra-line diff!)
  function renderInlineWordDiffPair(oldStr, newStr, ext) {
    if (oldStr.length > 1200 || newStr.length > 1200 || oldStr === newStr) {
      return {
        delHTML: highlightLine(oldStr, ext),
        addHTML: highlightLine(newStr, ext),
      };
    }
    let prefix = 0;
    const minLen = Math.min(oldStr.length, newStr.length);
    while (prefix < minLen && oldStr[prefix] === newStr[prefix]) prefix++;

    let suffix = 0;
    while (
      suffix < minLen - prefix &&
      oldStr[oldStr.length - 1 - suffix] === newStr[newStr.length - 1 - suffix]
    ) {
      suffix++;
    }

    // If lines have almost nothing in common, keep clean syntax highlighting instead of highlighting the entire line twice
    if (prefix === 0 && suffix === 0) {
      return {
        delHTML: highlightLine(oldStr, ext),
        addHTML: highlightLine(newStr, ext),
      };
    }

    const oldMid = oldStr.slice(prefix, oldStr.length - suffix);
    const newMid = newStr.slice(prefix, newStr.length - suffix);
    const preEsc = escapeHTML(oldStr.slice(0, prefix));
    const sufEsc = escapeHTML(suffix > 0 ? oldStr.slice(oldStr.length - suffix) : "");

    return {
      delHTML: preEsc + (oldMid ? `<span class="git-word-del">${escapeHTML(oldMid)}</span>` : "") + sufEsc,
      addHTML: preEsc + (newMid ? `<span class="git-word-add">${escapeHTML(newMid)}</span>` : "") + sufEsc,
    };
  }

  function renderParsedDiffHTML(patchText, mode = "split", filePath = "", maxRows = 320) {
    const hunks = parseUnifiedDiffHunks(patchText);
    if (hunks.length === 0) {
      return '<div style="padding:12px 14px;color:var(--text-dim);font-size:12px">(表示できるテキスト行差分はありません — 空ファイルまたはモード変更のみ)</div>';
    }
    const ext = fileExtFromPath(filePath);
    const rowCap = Math.max(80, maxRows || 320);
    let renderedRows = 0;
    let totalLogicalRows = 0;
    for (const hk of hunks) totalLogicalRows += hk.rows.length;
    let hitCap = false;

    const buildCapFooter = () => {
      if (!hitCap && !state.gitActiveFileTruncated) return "";
      return `
        <div style="padding:10px 14px;background:var(--bg-elevated);border-top:1px solid var(--border);display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px;font-size:12px">
          <span style="color:var(--text-muted)">
            ⚡ 軽快な動作と省メモリ保護のため先頭 <strong>${renderedRows}</strong> 行を表示しています${state.gitActiveFileTruncated ? " (サーバー側上限到達)" : ` (解析済み ${totalLogicalRows} 行)`}
          </span>
          <div class="git-form-inline">
            ${hitCap ? `<button class="fmb-btn primary" id="btnShowMoreDiffRows">+ さらに 400 行を表示</button>` : ""}
          </div>
        </div>
      `;
    };

    if (mode === "unified") {
      let html = '<div class="git-diff-table-wrap"><table class="git-diff-table"><tbody>';
      for (const hk of hunks) {
        if (renderedRows >= rowCap) { hitCap = true; break; }
        html += `<tr class="git-diff-hunk" data-hunk-row="1"><td colspan="4">${escapeHTML(hk.header)}</td></tr>`;
        let i = 0;
        const rows = hk.rows;
        while (i < rows.length) {
          if (renderedRows >= rowCap) { hitCap = true; break; }
          if (rows[i].type === "ctx") {
            const r = rows[i++];
            renderedRows++;
            html += `
              <tr>
                <td class="git-diff-ln">${r.oldLn ?? ""}</td>
                <td class="git-diff-ln">${r.newLn ?? ""}</td>
                <td class="git-diff-sign"> </td>
                <td class="git-diff-code full">${highlightLine(r.text, ext)}</td>
              </tr>
            `;
            continue;
          }
          const dels = [];
          const adds = [];
          while (i < rows.length && rows[i].type === "del") dels.push(rows[i++]);
          while (i < rows.length && rows[i].type === "add") adds.push(rows[i++]);
          const paired = dels.length === adds.length;
          for (let k = 0; k < dels.length; k++) {
            if (renderedRows >= rowCap) { hitCap = true; break; }
            const d = dels[k];
            renderedRows++;
            const codeHTML = paired ? renderInlineWordDiffPair(d.text, adds[k].text, ext).delHTML : highlightLine(d.text, ext);
            html += `
              <tr>
                <td class="git-diff-ln git-diff-del">${d.oldLn}</td>
                <td class="git-diff-ln git-diff-del"></td>
                <td class="git-diff-sign git-diff-del">−</td>
                <td class="git-diff-code full git-diff-del">${codeHTML}</td>
              </tr>
            `;
          }
          for (let k = 0; k < adds.length; k++) {
            if (renderedRows >= rowCap) { hitCap = true; break; }
            const a = adds[k];
            renderedRows++;
            const codeHTML = paired ? renderInlineWordDiffPair(dels[k].text, a.text, ext).addHTML : highlightLine(a.text, ext);
            html += `
              <tr>
                <td class="git-diff-ln git-diff-add"></td>
                <td class="git-diff-ln git-diff-add">${a.newLn}</td>
                <td class="git-diff-sign git-diff-add">+</td>
                <td class="git-diff-code full git-diff-add">${codeHTML}</td>
              </tr>
            `;
          }
        }
      }
      html += "</tbody></table>" + buildCapFooter() + "</div>";
      return html;
    }

    // Side-by-Side (Before / After) paired hunk renderer with Draggable Before/After Column Split Ratio & Hard Row Cap!
    const beforePct = Math.max(15, Math.min(85, state.gitDiffBeforePct || 50));
    const afterPct = Math.round((100 - beforePct) * 10) / 10;
    let html = `
      <div class="git-diff-table-wrap">
        <table class="git-diff-table side-by-side">
          <colgroup>
            <col style="width:44px" />
            <col style="width:20px" />
            <col class="git-col-before" style="width:calc((100% - 128px) * ${beforePct / 100})" />
            <col style="width:44px" />
            <col style="width:20px" />
            <col class="git-col-after" style="width:calc((100% - 128px) * ${afterPct / 100})" />
          </colgroup>
          <thead>
            <tr style="background:var(--bg-panel);border-bottom:1px solid var(--border);color:var(--text-muted);font-size:11px">
              <th class="git-diff-ln" style="padding:4px 6px">旧行</th>
              <th></th>
              <th style="position:relative;text-align:left;padding:4px 10px;border-right:1px solid var(--border)">
                <span>変更前 (Before)</span>
                <div class="git-diff-col-resizer" title="ドラッグして「変更前 / 変更後」の横幅比率を自由に調整（ダブルクリックで 50:50 にリセット）"></div>
              </th>
              <th class="git-diff-ln" style="padding:4px 6px">新行</th>
              <th></th>
              <th style="text-align:left;padding:4px 10px">変更後 (After)</th>
            </tr>
          </thead>
          <tbody>
    `;

    for (const hk of hunks) {
      if (renderedRows >= rowCap) { hitCap = true; break; }
      html += `<tr class="git-diff-hunk" data-hunk-row="1"><td colspan="6">${escapeHTML(hk.header)}</td></tr>`;
      let i = 0;
      const rows = hk.rows;
      while (i < rows.length) {
        if (renderedRows >= rowCap) { hitCap = true; break; }
        if (rows[i].type === "ctx") {
          const r = rows[i++];
          renderedRows++;
          const syn = highlightLine(r.text, ext);
          html += `
            <tr>
              <td class="git-diff-ln">${r.oldLn}</td>
              <td class="git-diff-sign"> </td>
              <td class="git-diff-code" style="border-right:1px solid var(--border)">${syn}</td>
              <td class="git-diff-ln">${r.newLn}</td>
              <td class="git-diff-sign"> </td>
              <td class="git-diff-code">${syn}</td>
            </tr>
          `;
          continue;
        }
        const dels = [];
        const adds = [];
        while (i < rows.length && rows[i].type === "del") dels.push(rows[i++]);
        while (i < rows.length && rows[i].type === "add") adds.push(rows[i++]);
        const maxLen = Math.max(dels.length, adds.length);
        for (let k = 0; k < maxLen; k++) {
          if (renderedRows >= rowCap) { hitCap = true; break; }
          renderedRows++;
          const d = dels[k];
          const a = adds[k];
          let leftHTML = "";
          let rightHTML = "";
          if (d && a) {
            const pair = renderInlineWordDiffPair(d.text, a.text, ext);
            leftHTML = pair.delHTML;
            rightHTML = pair.addHTML;
          } else if (d) {
            leftHTML = highlightLine(d.text, ext);
          } else if (a) {
            rightHTML = highlightLine(a.text, ext);
          }
          const leftLnCls = d ? "git-diff-ln git-diff-del" : "git-diff-ln git-diff-empty";
          const leftSignCls = d ? "git-diff-sign git-diff-del" : "git-diff-sign git-diff-empty";
          const leftCodeCls = d ? "git-diff-code git-diff-del" : "git-diff-code git-diff-empty";
          const rightLnCls = a ? "git-diff-ln git-diff-add" : "git-diff-ln git-diff-empty";
          const rightSignCls = a ? "git-diff-sign git-diff-add" : "git-diff-sign git-diff-empty";
          const rightCodeCls = a ? "git-diff-code git-diff-add" : "git-diff-code git-diff-empty";
          html += `
            <tr>
              <td class="${leftLnCls}">${d ? d.oldLn : ""}</td>
              <td class="${leftSignCls}">${d ? "−" : ""}</td>
              <td class="${leftCodeCls}" style="border-right:1px solid var(--border)">${leftHTML}</td>
              <td class="${rightLnCls}">${a ? a.newLn : ""}</td>
              <td class="${rightSignCls}">${a ? "+" : ""}</td>
              <td class="${rightCodeCls}">${rightHTML}</td>
            </tr>
          `;
        }
      }
    }

    html += "</tbody></table>" + buildCapFooter() + "</div>";
    return html;
  }

  function renderRefBadgeHTML(refStr) {
    const clean = (refStr || "").trim();
    if (!clean) return "";
    if (clean.startsWith("HEAD ->")) {
      const br = clean.replace(/^HEAD\s*->\s*/, "").trim();
      return `<span class="git-ref-tag head-ref" title="現在の HEAD ブランチ">◉ ${escapeHTML(br)}</span>`;
    }
    if (clean === "HEAD") {
      return `<span class="git-ref-tag head-ref">◉ HEAD</span>`;
    }
    if (clean.startsWith("tag:")) {
      const tg = clean.replace(/^tag:\s*/, "").trim();
      return `<span class="git-ref-tag tag" title="タグ">🏷 ${escapeHTML(tg)}</span>`;
    }
    if (clean.includes("/")) {
      return `<span class="git-ref-tag remote" title="リモート追跡ブランチ">🌐 ${escapeHTML(clean)}</span>`;
    }
    return `<span class="git-ref-tag" title="ローカルブランチ">🌿 ${escapeHTML(clean)}</span>`;
  }

  async function stepGitCommitSelection(delta) {
    const g = state.git || {};
    const commits = state.gitLogCommits || g.recentCommits || [];
    const hasWorking = (g.changes || []).length > 0;
    const orderedIds = [
      ...(hasWorking ? ["__working__"] : []),
      ...commits.map((c) => c.fullHash || c.hash),
    ];
    if (orderedIds.length === 0) return;

    let idx = orderedIds.findIndex((id) => id === state.gitSelectedHash || (id !== "__working__" && id.startsWith(state.gitSelectedHash || "__none__")));
    if (idx < 0) idx = 0;
    const nextIdx = Math.max(0, Math.min(orderedIds.length - 1, idx + delta));
    if (nextIdx === idx) return;

    await selectGitCommitFast(orderedIds[nextIdx], { scrollActiveIntoView: true });
  }

  function renderGitCenterView(opts = {}) {
    const container = $("gitCenterView");
    if (!container) return;

    // Preserve graph scroll position before rebuilding DOM
    const prevGraphScrollEl = $("gitGraphScroll");
    if (prevGraphScrollEl) {
      state.gitGraphScrollTop = prevGraphScrollEl.scrollTop;
    }

    renderGitCenterBreadcrumbs();

    const g = state.git || {};
    if (!g.available) {
      container.innerHTML = `
        <div class="git-mgmt-page">
          <div class="git-mgmt-card">
            <h3>⚠ Git コマンドが見つかりません</h3>
            <p style="font-size:12.5px;color:var(--text-muted)">システム PATH 上に <code>git</code> が見つかりませんでした。Git for Windows をインストールしてください。</p>
          </div>
        </div>
      `;
      return;
    }

    if (!g.isRepo) {
      container.innerHTML = `
        <div class="git-mgmt-page">
          <div class="git-mgmt-card">
            <h3>🏛 Git リポジトリの初期化 / クローン</h3>
            <p style="font-size:12.5px;color:var(--text-muted);line-height:1.6">
              現在のワークスペース (<code>${escapeHTML(state.workspaceDir)}</code>) はまだ Git リポジトリではありません。<br/>
              下のボタンから新規 Git リポジトリとして初期化するか、既存のリモートリポジトリを Clone して開くことができます。
            </p>
            <div class="git-form-inline">
              <button class="fmb-btn primary" id="btnCenterGitInit">🌿 このフォルダーで git init (初期ブランチ: main)</button>
              <button class="fmb-btn" id="btnCenterGitClone">📥 リモートリポジトリを Clone して開く...</button>
            </div>
          </div>
        </div>
      `;
      $("btnCenterGitInit").onclick = async () => {
        const res = await api("/api/git/init", { body: { defaultBranch: "main" } });
        state.git = res.git;
        state.tree = res.tree;
        renderGitPanel();
        renderFileTree();
        await loadGitHistoryData("");
        renderGitCenterView();
        toast("Git リポジトリを初期化しました");
      };
      $("btnCenterGitClone").onclick = () => promptGitCloneModal();
      return;
    }

    const ahead = g.repo?.ahead || 0;
    const behind = g.repo?.behind || 0;
    const changeCount = (g.changes || []).length;
    const branchCount = (g.branchDetails || g.branches || []).length;
    const remoteCount = (g.remotes || []).length;

    container.innerHTML = `
      <div class="git-hero-bar">
        <div class="git-hero-left">
          <div class="git-hero-title">
            <span>🌿</span>
            <span>${escapeHTML(g.repo?.name || state.config.name || "Repository")}</span>
          </div>
          <span class="sfv-pill">ブランチ: <strong>${escapeHTML(g.branch || "HEAD")}</strong></span>
          <span class="sfv-pill">HEAD: ${escapeHTML(g.repo?.headHash || "未コミット")} (${g.repo?.totalCommits || 0} commits)</span>
          ${g.repo?.upstream
            ? `<span class="sfv-pill ${ahead > 0 || behind > 0 ? "dirty" : "safe"}">🌐 ${escapeHTML(g.repo.upstream)} (↑${ahead} ↓${behind})</span>`
            : `<span class="sfv-pill">🌐 ${remoteCount > 0 ? `${escapeHTML(g.remotes[0].name)} (上流未設定)` : "リモート未設定"}</span>`}
          ${g.repo?.stateBanner ? `<span class="sfv-pill dirty">⚠ ${escapeHTML(g.repo.stateBanner)}</span>` : ""}
        </div>
        <div class="git-form-inline">
          <button class="fmb-btn" id="btnHeroFetch" title="リモート最新情報を取得">↻ Fetch</button>
          <button class="fmb-btn" id="btnHeroPull" title="リモートから取得してマージ">⬇ Pull${behind > 0 ? ` (${behind})` : ""}</button>
          <button class="fmb-btn ${ahead > 0 ? "primary" : ""}" id="btnHeroPush" title="ローカルコミットをリモートへ送信">⬆ Push${ahead > 0 ? ` (${ahead})` : ""}</button>
          <button class="fmb-btn" id="btnHeroRefresh" title="Git 状態を再読み込み">⟳ 更新</button>
          <button class="fmb-btn ${state.gitWorkspaceMaximized ? "active" : ""}" id="btnToggleGitFullWindow" title="左サイドバー・右インスペクタ・下部コンソールを一括で折りたたみ/復元し、Git 変更履歴画面をウィンドウ全体に広げます">
            ${state.gitWorkspaceMaximized ? "⤡ 周囲パネルを復元" : "⤢ 画面全体を広く使う"}
          </button>
        </div>
      </div>

      <div class="git-subtabs-bar">
        <button class="git-subtab ${state.gitSubtab === "history" ? "active" : ""}" data-gsub="history">
          📜 ソース管理グラフ &amp; コード変更差分
        </button>
        <button class="git-subtab ${state.gitSubtab === "branches" ? "active" : ""}" data-gsub="branches">
          🌿 ブランチ管理 (${branchCount})
        </button>
        <button class="git-subtab ${state.gitSubtab === "remotes" ? "active" : ""}" data-gsub="remotes">
          🌐 リモート &amp; Push / Pull (${remoteCount})
        </button>
        <button class="git-subtab ${state.gitSubtab === "repo" ? "active" : ""}" data-gsub="repo">
          🏛 レポジトリ・Stash (${(g.stashes || []).length})・タグ (${(g.tags || []).length})
        </button>
      </div>

      <div id="gitCenterBody" class="git-center-body"></div>
    `;

    $("btnHeroFetch").onclick = () => runGitQuickSync("fetch");
    $("btnHeroPull").onclick = () => runGitQuickSync("pull");
    $("btnHeroPush").onclick = () => runGitQuickSync("push");
    $("btnHeroRefresh").onclick = async () => {
      await refreshGitAndWorkspace({ reloadHistory: true });
      toast("Git 状態を最新化しました");
    };
    $("btnToggleGitFullWindow").onclick = () => {
      const left = $("leftSidebar");
      const leftRes = $("leftSidebarResizer");
      const right = $("inspectorPane");
      const rightRes = $("rightInspectorResizer");
      const bottom = $("bottomPanel");
      const bottomRes = $("bottomPanelResizer");

      if (!state.gitWorkspaceMaximized) {
        state.gitPrevShellState = {
          leftCollapsed: left.classList.contains("collapsed"),
          rightHidden: right.classList.contains("hidden"),
          bottomHidden: bottom.classList.contains("hidden"),
        };
        left.classList.add("collapsed");
        leftRes.classList.add("hidden");
        right.classList.add("hidden");
        rightRes.classList.add("hidden");
        bottom.classList.add("hidden");
        bottomRes.classList.add("hidden");
        state.gitWorkspaceMaximized = true;
      } else {
        const prev = state.gitPrevShellState || {};
        if (!prev.leftCollapsed) {
          left.classList.remove("collapsed");
          leftRes.classList.remove("hidden");
        }
        if (!prev.rightHidden) {
          right.classList.remove("hidden");
          rightRes.classList.remove("hidden");
        }
        if (!prev.bottomHidden) {
          bottom.classList.remove("hidden");
          bottomRes.classList.remove("hidden");
        }
        state.gitWorkspaceMaximized = false;
      }
      renderGitCenterView();
    };

    container.querySelectorAll(".git-subtab").forEach((btn) => {
      btn.onclick = async () => {
        state.gitSubtab = btn.dataset.gsub;
        if (state.gitSubtab === "history" && state.gitLogCommits === null) {
          await loadGitHistoryData(state.gitSelectedHash);
        }
        renderGitCenterView();
      };
    });

    const bodyEl = $("gitCenterBody");
    if (state.gitSubtab === "history") {
      renderGitHistorySubtab(bodyEl, g, changeCount, opts);
    } else if (state.gitSubtab === "branches") {
      renderGitBranchesSubtab(bodyEl, g);
    } else if (state.gitSubtab === "remotes") {
      renderGitRemotesSubtab(bodyEl, g);
    } else {
      renderGitRepoSubtab(bodyEl, g);
    }
  }

  function renderGitHistorySubtab(bodyEl, g, changeCount, opts = {}) {
    const refOpts = [
      `<option value="--all" ${state.gitLogRef === "--all" ? "selected" : ""}>すべてのブランチ・タグ (--all)</option>`,
      ...(g.branches || []).map((b) => `<option value="${escapeHTML(b)}" ${state.gitLogRef === b ? "selected" : ""}>🌿 ${escapeHTML(b)}</option>`),
      ...(g.remoteBranches || []).map((rb) => `<option value="${escapeHTML(rb.name)}" ${state.gitLogRef === rb.name ? "selected" : ""}>🌐 ${escapeHTML(rb.name)}</option>`),
      ...(g.tags || []).map((tg) => `<option value="${escapeHTML(tg.name)}" ${state.gitLogRef === tg.name ? "selected" : ""}>🏷 tag: ${escapeHTML(tg.name)}</option>`),
    ].join("");

    const commits = state.gitLogCommits || g.recentCommits || [];
    const detail = state.gitCommitDetail;
    const isVert = state.gitLayout !== "horizontal";
    const zoom = state.gitPaneZoom || "split"; // "split" | "graph_max" | "diff_max"
    const paneSizeStyle = isVert
      ? `height:${Math.max(8, Math.min(92, state.gitGraphHeightPct))}%`
      : `width:${Math.max(150, Math.min(1400, state.gitGraphWidthPx))}px`;
    const cw = state.gitColWidths || { graph: 96, desc: 430, stat: 125, author: 145, date: 185, hash: 96 };

    bodyEl.innerHTML = `
      <div class="git-history-toolbar">
        <div class="git-form-inline">
          <label style="color:var(--text-muted)">ブランチ:</label>
          <select id="gitHistRefSelect" class="ide-select" style="width:auto;min-width:155px">${refOpts}</select>
          <input type="text" id="gitHistSearchInput" class="ide-input small" style="width:175px" value="${escapeHTML(state.gitLogSearch || "")}" placeholder="メッセージ検索..." />
          <button class="fmb-btn" id="btnGitHistSearch">🔍</button>
          ${state.gitLogSearch ? `<button class="fmb-btn" id="btnGitHistClear">✕</button>` : ""}
          <button class="fmb-btn" id="btnPrevCommitNav" title="1つ新しい履歴へ (↑キー)">▲</button>
          <button class="fmb-btn" id="btnNextCommitNav" title="1つ古い履歴へ (↓キー)">▼</button>
          ${changeCount > 0 ? `
            <button class="fmb-btn ${state.gitSelectedHash === "__working__" ? "active" : ""}" id="btnShowWorkingChanges">
              📝 未コミット (${changeCount})
            </button>
          ` : ""}
        </div>
        <div class="git-form-inline">
          <span style="color:var(--text-dim);font-size:11px">領域プリセット:</span>
          <button class="fmb-btn ${zoom === "graph_max" ? "active" : ""}" id="btnZoomGraphMax" title="変更履歴グラフ一覧を 100% 最大表示">⤒ 履歴のみ拡大</button>
          <button class="fmb-btn ${zoom === "split" ? "active" : ""}" id="btnZoomSplit" title="変更履歴グラフとコード差分を両方表示（境界ドラッグで比率自由調整）">◫ 分割</button>
          <button class="fmb-btn ${zoom === "diff_max" ? "active" : ""}" id="btnZoomDiffMax" title="コード変更差分エリアを 100% 最大表示">⤓ 差分のみ拡大</button>
          <button class="fmb-btn" id="btnResetAllGitSizes" title="すべての分割バーと列幅を標準サイズにリセット">↺ 幅リセット</button>
          <span style="opacity:0.3">|</span>
          <button class="fmb-btn ${state.gitDiffMode === "split" ? "active" : ""}" id="btnDiffModeSplit">◫ 左右比較</button>
          <button class="fmb-btn ${state.gitDiffMode === "unified" ? "active" : ""}" id="btnDiffModeUnified">☰ 統合差分</button>
          <button class="fmb-btn" id="btnToggleGitLayout" title="履歴グラフとコード差分の配置を 上下分割 ⇄ 左右分割 で切替">
            ${isVert ? "⊟ 上下配置" : "◫ 左右配置"}
          </button>
        </div>
      </div>

      <div class="git-history-workspace ${isVert ? "layout-vertical" : "layout-horizontal"}" id="gitHistoryWorkspace">
        <!-- PANE 1: VS CODE SOURCE CONTROL GRAPH TABLE (RESIZABLE HEIGHT/WIDTH & RESIZABLE COLUMNS) -->
        <div class="git-graph-pane ${zoom === "diff_max" ? "hidden" : ""} ${zoom === "graph_max" ? "maximized" : ""}" id="gitGraphPane" style="${paneSizeStyle}">
          <div class="git-graph-scroll" id="gitGraphScroll">
            <table class="git-graph-table" id="gitGraphTable">
              <colgroup>
                <col data-gcol="graph" style="width:${cw.graph}px" />
                <col data-gcol="desc" style="width:${cw.desc}px" />
                <col data-gcol="stat" style="width:${cw.stat}px" />
                <col data-gcol="author" style="width:${cw.author}px" />
                <col data-gcol="date" style="width:${cw.date}px" />
                <col data-gcol="hash" style="width:${cw.hash}px" />
              </colgroup>
              <thead>
                <tr>
                  <th style="padding-left:10px">グラフ<div class="git-col-resizer" data-resize-col="graph" title="列幅をドラッグ調整"></div></th>
                  <th>コミット内容 (ブランチ / タグ / メッセージ)<div class="git-col-resizer" data-resize-col="desc" title="列幅をドラッグ調整"></div></th>
                  <th>変更量<div class="git-col-resizer" data-resize-col="stat" title="列幅をドラッグ調整"></div></th>
                  <th>作成者<div class="git-col-resizer" data-resize-col="author" title="列幅をドラッグ調整"></div></th>
                  <th>日時<div class="git-col-resizer" data-resize-col="date" title="列幅をドラッグ調整"></div></th>
                  <th>コミットID<div class="git-col-resizer" data-resize-col="hash" title="列幅をドラッグ調整"></div></th>
                </tr>
              </thead>
              <tbody id="gitGraphTbody"></tbody>
            </table>
          </div>
        </div>

        <!-- DRAGGABLE SASH 1: GRAPH PANE <-> INSPECTOR WORKSPACE -->
        <div class="git-history-resizer ${zoom === "split" ? "" : "hidden"}" id="gitHistoryResizer" title="ドラッグして「変更履歴グラフ」と「変更ファイル・コード差分」の領域比率を自由に調整（ダブルクリックで標準位置にリセット）"></div>

        <!-- PANE 2: SELECTED COMMIT SUMMARY + CHANGED FILES TREE + DIFF EDITOR -->
        <div class="git-inspector-workspace ${zoom === "graph_max" ? "hidden" : ""}" id="gitInspectorWorkspace">
          <div class="git-commit-sidebar-pane ${state.gitFilesPaneCollapsed ? "hidden" : ""}" id="gitCommitSidebarPane" style="width:${Math.max(130, state.gitFilesPaneWidth)}px"></div>
          <!-- DRAGGABLE SASH 2: COMMIT/FILES PANE <-> CODE DIFF EDITOR -->
          <div class="git-sash-v ${state.gitFilesPaneCollapsed ? "hidden" : ""}" id="gitInspectorResizer" title="ドラッグして「コミット詳細・変更ファイル一覧」と「コード変更差分」の横幅を自由に調整（ダブルクリックで標準幅にリセット）"></div>
          <div class="git-diff-scroll-pane" id="gitDiffScrollPane"></div>
        </div>
      </div>
    `;

    $("gitHistRefSelect").onchange = async (e) => {
      state.gitLogRef = e.target.value;
      state.gitFilterFile = "";
      state.gitGraphScrollTop = 0;
      state.gitSnapshotPreview = null;
      await loadGitHistoryData("");
      renderGitCenterView();
    };
    const triggerSearch = async () => {
      state.gitLogSearch = $("gitHistSearchInput").value.trim();
      state.gitFilterFile = "";
      state.gitGraphScrollTop = 0;
      await loadGitHistoryData("");
      renderGitCenterView();
    };
    $("btnGitHistSearch").onclick = triggerSearch;
    $("gitHistSearchInput").onkeydown = (e) => {
      if (e.key === "Enter") triggerSearch();
    };
    const btnClear = $("btnGitHistClear");
    if (btnClear) {
      btnClear.onclick = async () => {
        state.gitLogSearch = "";
        state.gitGraphScrollTop = 0;
        await loadGitHistoryData("");
        renderGitCenterView();
      };
    }
    $("btnPrevCommitNav").onclick = () => stepGitCommitSelection(-1);
    $("btnNextCommitNav").onclick = () => stepGitCommitSelection(1);

    const btnWorking = $("btnShowWorkingChanges");
    if (btnWorking) {
      btnWorking.onclick = () => selectGitCommitFast("__working__", { scrollActiveIntoView: true });
    }
    $("btnDiffModeSplit").onclick = () => {
      if (state.gitDiffMode === "split") return;
      state.gitDiffMode = "split";
      $("btnDiffModeSplit")?.classList.add("active");
      $("btnDiffModeUnified")?.classList.remove("active");
      renderGitCommitInspectorOnly(g);
    };
    $("btnDiffModeUnified").onclick = () => {
      if (state.gitDiffMode === "unified") return;
      state.gitDiffMode = "unified";
      $("btnDiffModeUnified")?.classList.add("active");
      $("btnDiffModeSplit")?.classList.remove("active");
      renderGitCommitInspectorOnly(g);
    };
    $("btnToggleGitLayout").onclick = () => {
      state.gitLayout = state.gitLayout === "horizontal" ? "vertical" : "horizontal";
      state.gitPaneZoom = "split";
      localStorage.setItem("gleam_ide_git_layout", state.gitLayout);
      renderGitCenterView();
    };
    $("btnZoomGraphMax").onclick = () => {
      state.gitPaneZoom = state.gitPaneZoom === "graph_max" ? "split" : "graph_max";
      renderGitCenterView();
    };
    $("btnZoomSplit").onclick = () => {
      state.gitPaneZoom = "split";
      renderGitCenterView();
    };
    $("btnZoomDiffMax").onclick = () => {
      state.gitPaneZoom = state.gitPaneZoom === "diff_max" ? "split" : "diff_max";
      renderGitCenterView();
    };
    $("btnResetAllGitSizes").onclick = () => {
      state.gitPaneZoom = "split";
      state.gitGraphHeightPct = 42;
      state.gitGraphWidthPx = 450;
      state.gitFilesPaneWidth = 305;
      state.gitFilesPaneCollapsed = false;
      state.gitMetaHeightPx = 195;
      state.gitMetaCollapsed = false;
      state.gitDiffBeforePct = 50;
      state.gitColWidths = { graph: 96, desc: 430, stat: 125, author: 145, date: 185, hash: 96 };
      ["gleam_ide_git_graph_h", "gleam_ide_git_graph_w", "gleam_ide_git_files_w", "gleam_ide_git_files_collapsed", "gleam_ide_git_meta_h", "gleam_ide_git_diff_split", "gleam_ide_git_cols"].forEach((k) => localStorage.removeItem(k));
      renderGitCenterView();
      toast("Git 変更履歴の表示領域サイズをすべて標準にリセットしました");
    };

    // 1. Wire draggable splitter between Commit Graph Pane and Diff Workspace (wide 6%..94% range, Pointer-Capture safe!)
    const resizer = $("gitHistoryResizer");
    const wsBox = $("gitHistoryWorkspace");
    const graphPane = $("gitGraphPane");
    bindPointerSash(resizer, {
      getAxis: () => (isVert ? "row" : "col"),
      onDrag: (ev) => {
        const rect = wsBox.getBoundingClientRect();
        if (isVert) {
          const pct = Math.max(8, Math.min(92, ((ev.clientY - rect.top) / Math.max(1, rect.height)) * 100));
          state.gitGraphHeightPct = Math.round(pct * 10) / 10;
          graphPane.style.height = state.gitGraphHeightPct + "%";
          localStorage.setItem("gleam_ide_git_graph_h", String(state.gitGraphHeightPct));
        } else {
          const px = Math.max(150, Math.min(Math.floor(rect.width - 160), ev.clientX - rect.left));
          state.gitGraphWidthPx = Math.round(px);
          graphPane.style.width = state.gitGraphWidthPx + "px";
          localStorage.setItem("gleam_ide_git_graph_w", String(state.gitGraphWidthPx));
        }
      },
      onDoubleClick: () => {
        if (isVert) {
          state.gitGraphHeightPct = 42;
          graphPane.style.height = "42%";
          localStorage.setItem("gleam_ide_git_graph_h", "42");
        } else {
          state.gitGraphWidthPx = 450;
          graphPane.style.width = "450px";
          localStorage.setItem("gleam_ide_git_graph_w", "450");
        }
      },
    });

    // 2. Wire draggable vertical splitter between Commit/Files Sidebar and Code Diff Editor!
    const inspResizer = $("gitInspectorResizer");
    const inspBox = $("gitInspectorWorkspace");
    const commitSideEl = $("gitCommitSidebarPane");
    if (inspResizer && inspBox && commitSideEl) {
      bindPointerSash(inspResizer, {
        getAxis: () => "col",
        onDrag: (ev) => {
          const rect = inspBox.getBoundingClientRect();
          const nextW = Math.max(130, Math.min(Math.floor(rect.width - 160), ev.clientX - rect.left));
          state.gitFilesPaneWidth = Math.round(nextW);
          commitSideEl.style.width = state.gitFilesPaneWidth + "px";
          localStorage.setItem("gleam_ide_git_files_w", String(state.gitFilesPaneWidth));
        },
        onDoubleClick: () => {
          state.gitFilesPaneWidth = 305;
          commitSideEl.style.width = "305px";
          localStorage.setItem("gleam_ide_git_files_w", "305");
        },
      });
    }

    // 3. Wire draggable column resizers on Commit Graph Table headers!
    const graphTable = $("gitGraphTable");
    if (graphTable) {
      graphTable.querySelectorAll(".git-col-resizer").forEach((handle) => {
        let startX = 0;
        let startW = 120;
        const key = handle.dataset.resizeCol;
        const colEl = graphTable.querySelector(`col[data-gcol="${key}"]`);
        if (!colEl) return;
        bindPointerSash(handle, {
          getAxis: () => "col",
          onStart: (e) => {
            e.stopPropagation();
            startX = e.clientX;
            startW = state.gitColWidths[key] || 120;
          },
          onDrag: (ev) => {
            const nextW = Math.max(52, Math.min(1200, startW + (ev.clientX - startX)));
            state.gitColWidths[key] = Math.round(nextW);
            colEl.style.width = state.gitColWidths[key] + "px";
            localStorage.setItem("gleam_ide_git_cols", JSON.stringify(state.gitColWidths));
          },
          onDoubleClick: (e) => {
            e.stopPropagation();
            state.gitColWidths = { graph: 96, desc: 430, stat: 125, author: 145, date: 185, hash: 96 };
            localStorage.removeItem("gleam_ide_git_cols");
            renderGitCenterView();
          },
        });
      });
    }

    // Render Multi-Lane Color SVG Git Graph Rows
    const tbody = $("gitGraphTbody");
    const graphNodes = computeCommitGraphLanes(commits, changeCount > 0, g.repo?.headFullHash || "");

    if (graphNodes.length === 0) {
      tbody.innerHTML = `
        <tr>
          <td colspan="6" style="padding:20px 16px;color:var(--text-muted)">
            ${state.gitLogSearch
              ? `「${escapeHTML(state.gitLogSearch)}」に一致するコミット履歴はありません。`
              : "まだコミット履歴がありません。左サイドバーから最初のコミットを作成してください。"}
          </td>
        </tr>
      `;
    }

    for (const node of graphNodes) {
      const tr = document.createElement("tr");
      if (node.isWorking) {
        const isSel = state.gitSelectedHash === "__working__";
        tr.className = "git-graph-row" + (isSel ? " active" : "");
        tr.dataset.commitId = "__working__";
        tr.innerHTML = `
          <td class="col-graph">${renderCommitGraphRowSVG(node, 30, 14)}</td>
          <td class="col-desc">
            <div class="git-desc-inner">
              <span class="git-ref-tag" style="background:rgba(245,176,65,0.2);border-color:rgba(245,176,65,0.5);color:var(--warn-amber)">● 未コミット</span>
              <span class="git-desc-subject">作業ツリーおよびステージ済みの未コミット変更 (${changeCount} ファイル)</span>
            </div>
          </td>
          <td><span class="sfv-pill dirty">${changeCount} files</span></td>
          <td><span class="git-author-cell">Working Tree</span></td>
          <td style="color:var(--warn-amber);font-size:11.5px">現在編集中の変更</td>
          <td><span class="git-hash-pill" style="color:var(--warn-amber)">WORKING</span></td>
        `;
        tr.onclick = () => selectGitCommitFast("__working__");
        tbody.appendChild(tr);
        continue;
      }

      const cm = node.commit;
      const full = cm.fullHash || cm.hash;
      const isSelected = state.gitSelectedHash === full || state.gitSelectedHash === cm.hash;
      tr.className = "git-graph-row" + (isSelected ? " active" : "");
      tr.dataset.commitId = full;
      tr.dataset.shortHash = cm.hash || "";

      const refBadges = (cm.refs || []).map(renderRefBadgeHTML).join("");
      const av = authorInitialsAndColor(cm.author);
      const statHTML = renderMiniStatBarsHTML(cm.additions || 0, cm.deletions || 0) ||
        (cm.filesChanged ? `<span style="color:var(--text-dim);font-size:11px">${cm.filesChanged} files</span>` : '<span style="color:var(--text-dim);font-size:11px">—</span>');
      const dateLabel = cm.shortDate
        ? `${escapeHTML(cm.shortDate)} <span style="color:var(--text-dim)">(${escapeHTML(cm.date || "")})</span>`
        : escapeHTML(cm.date || "");

      tr.innerHTML = `
        <td class="col-graph">${renderCommitGraphRowSVG(node, 30, 14)}</td>
        <td class="col-desc" title="${escapeHTML(cm.subject || "")}">
          <div class="git-desc-inner">
            ${refBadges}
            <span class="git-desc-subject">${escapeHTML(cm.subject || "(no message)")}</span>
          </div>
        </td>
        <td>${statHTML}</td>
        <td>
          <span class="git-author-cell">
            <span class="git-avatar-dot" style="background:${av.bg}">${escapeHTML(av.initials)}</span>
            <span>${escapeHTML(cm.author || "")}</span>
          </span>
        </td>
        <td style="font-size:11.5px;color:var(--text-muted)">${dateLabel}</td>
        <td><span class="git-hash-pill">${escapeHTML(cm.hash)}</span></td>
      `;
      tr.onclick = () => selectGitCommitFast(full);
      tbody.appendChild(tr);
    }

    // Restore scrollTop on #gitGraphScroll (or scroll active row into view when stepping with ↑/↓)
    const graphScrollEl = $("gitGraphScroll");
    if (graphScrollEl) {
      graphScrollEl.scrollTop = state.gitGraphScrollTop || 0;
      graphScrollEl.addEventListener("scroll", () => {
        state.gitGraphScrollTop = graphScrollEl.scrollTop;
      }, { passive: true });
      if (opts.scrollActiveIntoView) {
        const activeRow = tbody.querySelector(".git-graph-row.active");
        if (activeRow) activeRow.scrollIntoView({ block: "nearest" });
      }
    }

    renderGitCommitInspectorOnly(g);
  }

  function renderGitCommitInspectorOnly(g = state.git) {
    // Render Bottom/Right Commit Sidebar (Summary + Changed Files Tree) & Single-File On-Demand Diff Pane (VS Code-fast, bounded DOM!)
    const sidePane = $("gitCommitSidebarPane");
    const diffPane = $("gitDiffScrollPane");
    const inspResizer = $("gitInspectorResizer");
    if (!sidePane || !diffPane) return;

    sidePane.classList.toggle("hidden", Boolean(state.gitFilesPaneCollapsed));
    if (inspResizer) {
      inspResizer.classList.toggle("hidden", Boolean(state.gitFilesPaneCollapsed));
    }

    const detail = state.gitCommitDetail;
    if (!detail) {
      sidePane.innerHTML = `
        <div class="git-commit-meta-card">
          <div style="color:var(--text-muted);font-size:12px;line-height:1.5">変更履歴グラフからコミットをクリック（またはマウスホイールでスクロールして選択）すると、変更ファイル一覧が表示されます。</div>
        </div>
      `;
      diffPane.innerHTML = `
        <div class="git-mgmt-card">
          <div style="color:var(--text-muted);font-size:12.5px">コミットを選択すると、ここに具体的なコード変更差分（変更前 Before / 変更後 After）が表示されます。</div>
        </div>
      `;
      return;
    }

    const files = detail.files || [];
    const activeFileObj = pickDefaultCommitFile(detail, state.gitFilterFile);
    if (activeFileObj && state.gitFilterFile !== activeFileObj.path) {
      state.gitFilterFile = activeFileObj.path;
      // Trigger async on-demand diff load if not loaded yet
      if (!state.gitActiveFileLoading && !state.gitActiveFilePatch && !activeFileObj.binary) {
        selectAndLoadSingleCommitFileDiff(detail, activeFileObj.path, () => renderGitCommitInspectorOnly(g));
      }
    }
    const activeIdx = activeFileObj ? files.indexOf(activeFileObj) : -1;

    const nextInspectorKey = `${detail.fullHash || detail.hash || ""}|${state.gitFilterFile || ""}`;
    const commitChanged = nextInspectorKey !== lastRenderedInspectorKey;
    lastRenderedInspectorKey = nextInspectorKey;

    const av = authorInitialsAndColor(detail.author);
    const parentPills = (detail.parents || [])
      .map((p) => `<button class="fmb-btn git-parent-jump" data-parent="${escapeHTML(p)}" title="親コミットの履歴へジャンプ">親: ${escapeHTML(p.slice(0, 7))}</button>`)
      .join("");
    const refBadges = (detail.refs || []).map(renderRefBadgeHTML).join("");

    const metaBoxStyle = state.gitMetaCollapsed
      ? "height:auto"
      : `height:${Math.max(68, state.gitMetaHeightPx)}px`;

    sidePane.innerHTML = `
      <div class="git-vsc-sec-hdr" id="gitMetaToggleHdr" style="border-bottom:1px solid var(--border)">
        <div class="git-vsc-sec-left">
          <span>${state.gitMetaCollapsed ? "▸" : "▾"}</span>
          <span>コミット詳細</span>
          <span class="git-hash-pill" style="font-size:10px">${escapeHTML(detail.isWorkingTree ? "WORKING" : (detail.hash || ""))}</span>
        </div>
        ${renderMiniStatBarsHTML(detail.totalAdditions || 0, detail.totalDeletions || 0)}
      </div>
      <div class="git-meta-scroll-box ${state.gitMetaCollapsed ? "hidden" : ""}" id="gitMetaScrollBox" style="${metaBoxStyle}">
        <div class="git-commit-meta-card">
          <div style="font-size:13px;font-weight:700;color:var(--text-main);line-height:1.4;word-break:break-word">${escapeHTML(detail.subject || "(no subject)")}</div>
          ${refBadges ? `<div style="display:flex;flex-wrap:wrap;gap:4px">${refBadges}</div>` : ""}
          ${detail.body ? `<pre style="margin:2px 0;padding:6px 8px;background:var(--bg-panel);border:1px solid var(--border);border-radius:4px;font-family:var(--editor-font);font-size:11.5px;white-space:pre-wrap;color:var(--text-muted)">${escapeHTML(detail.body)}</pre>` : ""}
          <div style="display:flex;align-items:center;gap:7px;font-size:11.5px;color:var(--text-muted)">
            <span class="git-avatar-dot" style="background:${av.bg}">${escapeHTML(av.initials)}</span>
            <div style="min-width:0;overflow:hidden;text-overflow:ellipsis">
              <strong style="color:var(--text-main)">${escapeHTML(detail.author || "")}</strong>
              <div style="font-size:10.5px;color:var(--text-dim)">${escapeHTML(detail.iso || detail.date || "")}</div>
            </div>
          </div>
          ${parentPills ? `<div class="git-form-inline">${parentPills}</div>` : ""}
          ${!detail.isWorkingTree ? `
            <div class="git-form-inline" style="padding-top:4px;border-top:1px solid var(--border)">
              <button class="fmb-btn" id="btnCopyCommitSha" title="40文字フルコミットハッシュをコピー">📋 SHA</button>
              <button class="fmb-btn" id="btnBranchFromCommit" title="このコミットから新規ブランチ作成">🌿 分岐</button>
              <button class="fmb-btn" id="btnTagCommit" title="このコミットにタグ追加">🏷 タグ</button>
              <button class="fmb-btn" id="btnRevertCommit" title="このコミットを打ち消す (git revert)">↩ Revert</button>
            </div>
          ` : `
            <div class="git-form-inline" style="padding-top:4px;border-top:1px solid var(--border)">
              <button class="fmb-btn primary" id="btnFocusCommitSidebar" style="width:100%;justify-content:center">✓ 左サイドバーでコミットする</button>
            </div>
          `}
        </div>
      </div>

      <!-- DRAGGABLE SASH 3: COMMIT METADATA <-> CHANGED FILES LIST -->
      <div class="git-sash-h ${state.gitMetaCollapsed ? "hidden" : ""}" id="gitMetaFilesResizer" title="ドラッグして「コミット詳細」と「変更ファイル一覧」の高さ比率を調整（ダブルクリックでリセット）"></div>

      <div class="git-files-tree-scroll" id="gitFilesTreeScroll">
        <div class="git-files-hdr">
          <span>変更されたファイル (${files.length})</span>
          <span style="font-size:10.5px;color:var(--text-dim)">クリックで差分切替</span>
        </div>
        <div id="gitChangedFilesTree">
          ${files.length === 0
            ? `<div style="padding:12px;color:var(--text-dim);font-size:12px">(このコミットでのファイル変更はありません)</div>`
            : files.slice(0, 200).map((f) => {
                const stKey = (f.status || "M")[0];
                const realPath = f.rawPath || f.path;
                const isBin = Boolean(f.binary) || isNonTextBinaryPath(realPath);
                const { base, dir } = splitPathBaseAndDir(f.path);
                const isSelectedFile = activeFileObj && f.path === activeFileObj.path;
                return `
                  <div class="git-changed-file-item ${isSelectedFile ? "active" : ""}" data-fpath="${escapeHTML(f.path)}" title="${escapeHTML(f.oldPath ? `${f.oldPath} → ${f.path}` : f.path)}">
                    <div style="display:flex;align-items:center;gap:6px;min-width:0;flex:1">
                      <span>${fileIcon(base, false, false)}</span>
                      <div style="min-width:0;flex:1;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">
                        <span class="git-file-base">${escapeHTML(base)}</span>
                        ${dir ? ` <span class="git-file-dir">${escapeHTML(dir)}</span>` : ""}
                      </div>
                    </div>
                    <div style="display:flex;align-items:center;gap:5px;flex-shrink:0">
                      ${isBin
                        ? `<span class="sfv-pill">Bin</span>`
                        : (!detail.isWorkingTree ? `<span class="git-stat-add" style="font-size:11px">+${f.additions || 0}</span><span class="git-stat-del" style="font-size:11px">-${f.deletions || 0}</span>` : "")}
                      <span class="git-status-badge st-${escapeHTML(stKey)}">${escapeHTML(f.status || "M")}</span>
                    </div>
                  </div>
                `;
              }).join("")}
        </div>
      </div>
    `;

    // Right Sub-Pane: Single-File VS Code Diff View (bounded DOM, instant switching, zero multi-file memory flood!)
    let diffHTML = `
      <div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px;flex-shrink:0">
        <div class="git-form-inline" style="font-size:12px;color:var(--text-muted)">
          <button class="fmb-btn" id="btnToggleFilesSidebar" title="左の「コミット詳細・変更ファイル一覧」ペインを折りたたみ / 表示してコード差分を広く表示">
            ${state.gitFilesPaneCollapsed ? `▶ ファイル一覧を表示 (${files.length})` : "◀ ファイル一覧を隠す"}
          </button>
          ${files.length > 1 ? `
            <button class="fmb-btn" id="btnPrevChangedFile" ${activeIdx <= 0 ? "disabled" : ""} title="前の変更ファイルへ">◀ 前ファイル</button>
            <span style="font-size:11.5px;color:var(--text-muted)">${activeIdx + 1} / ${files.length}</span>
            <button class="fmb-btn" id="btnNextChangedFile" ${activeIdx < 0 || activeIdx >= files.length - 1 ? "disabled" : ""} title="次の変更ファイルへ">次ファイル ▶</button>
          ` : ""}
        </div>
        <div class="git-form-inline">
          ${state.gitPaneZoom === "diff_max" ? `<button class="fmb-btn" id="btnRestoreGraphFromDiff">◫ 履歴グラフを再表示</button>` : ""}
          <button class="fmb-btn" id="btnPrevDiffHunk" title="前の変更ブロック (@@) へスクロール">▲ 前の変更箇所</button>
          <button class="fmb-btn" id="btnNextDiffHunk" title="次の変更ブロック (@@) へスクロール">▼ 次の変更箇所</button>
          <button class="fmb-btn" id="btnDiffScrollTop" title="差分ビューの先頭へ戻る">↑ 先頭へ</button>
        </div>
      </div>
    `;

    if (state.gitSnapshotPreview && !detail.isWorkingTree) {
      const snap = state.gitSnapshotPreview;
      diffHTML += `
        <div class="git-diff-file-card" id="gitSnapshotCard" style="border-color:var(--accent)">
          <div class="git-diff-file-hdr">
            <div style="display:flex;align-items:center;gap:8px">
              <span class="sfv-pill">🕒 コミット ${escapeHTML(snap.hash)} 時点のファイル全文</span>
              <strong style="font-family:var(--editor-font)">${escapeHTML(snap.path)}</strong>
            </div>
            <div class="git-form-inline">
              <button class="fmb-btn" id="btnCopySnapshotCode">📋 コードをコピー</button>
              <button class="fmb-btn" id="btnOpenCurrentFromSnap">📄 現在のファイルを開く</button>
              <button class="fmb-btn" id="btnCloseSnapshotCard">✕ 閉じる</button>
            </div>
          </div>
          <pre style="margin:0;padding:12px 14px;max-height:360px;overflow:auto;background:var(--bg-editor);font-family:var(--editor-font);font-size:12.5px;line-height:1.55">${highlightLineBlock(snap.content, fileExtFromPath(snap.path))}</pre>
        </div>
      `;
    }

    if (!activeFileObj) {
      diffHTML += `
        <div class="git-mgmt-card">
          <div style="color:var(--text-muted);font-size:12.5px">(このコミットに表示可能な変更ファイルはありません)</div>
        </div>
      `;
    } else {
      const f = activeFileObj;
      const stKey = (f.status || "M")[0];
      const realPath = f.rawPath || f.path;
      const isBin = Boolean(f.binary) || isNonTextBinaryPath(realPath);
      const labelPath = f.oldPath ? `${f.oldPath} → ${f.path}` : f.path;

      let bodySection = "";
      if (isBin) {
        bodySection = `<div style="padding:16px;color:var(--text-muted);font-size:12.5px;line-height:1.6">🛡 <strong>バイナリファイル</strong>（<code>${escapeHTML(realPath)}</code>）のため、メモリ保護によりテキスト行差分の展開をスキップしています。<br/>バイナリ内容を確認・編集する場合は右上の「📄 エディタで開く」から安全に Hex ビューで参照できます。</div>`;
      } else if (state.gitActiveFileLoading) {
        bodySection = `<div style="padding:18px 16px;color:var(--text-muted);font-size:12.5px">⏳ <code>${escapeHTML(realPath)}</code> の差分を読み込み中...</div>`;
      } else {
        bodySection = renderParsedDiffHTML(state.gitActiveFilePatch || f.patch || "", state.gitDiffMode, realPath, state.gitDiffMaxRows || 320);
      }

      diffHTML += `
        <div class="git-diff-file-card" id="gitDiffCard_active">
          <div class="git-diff-file-hdr">
            <div style="display:flex;align-items:center;gap:8px;min-width:0">
              <span class="git-status-badge st-${escapeHTML(stKey)}">${escapeHTML(f.status || "M")}</span>
              <span>${fileIcon(realPath, false, false)}</span>
              <strong style="font-family:var(--editor-font);word-break:break-all">${escapeHTML(labelPath)}</strong>
              ${isBin ? `<span class="sfv-pill">バイナリ保護</span>` : renderMiniStatBarsHTML(f.additions || 0, f.deletions || 0)}
            </div>
            <div class="git-form-inline">
              ${!detail.isWorkingTree && f.status !== "D" && !isBin ? `<button class="fmb-btn git-btn-file-at" data-fpath="${escapeHTML(realPath)}">🕒 当時の全文</button>` : ""}
              ${f.status !== "D" ? `<button class="fmb-btn git-btn-open-cur" data-fpath="${escapeHTML(realPath)}">📄 エディタで開く</button>` : ""}
            </div>
          </div>
          ${bodySection}
        </div>
      `;
    }

    diffPane.innerHTML = diffHTML;
    if (commitChanged) {
      diffPane.scrollTop = 0;
    }

    // 4. Wire Commit Meta <-> Changed Files horizontal sash & collapse toggle
    $("gitMetaToggleHdr").onclick = () => {
      state.gitMetaCollapsed = !state.gitMetaCollapsed;
      renderGitCommitInspectorOnly(g);
    };
    const metaSash = $("gitMetaFilesResizer");
    const metaScrollBox = $("gitMetaScrollBox");
    if (metaSash && metaScrollBox) {
      let startY = 0;
      let startH = 195;
      let maxH = 400;
      bindPointerSash(metaSash, {
        getAxis: () => "row",
        onStart: (e) => {
          startY = e.clientY;
          startH = metaScrollBox.getBoundingClientRect().height;
          maxH = Math.max(120, sidePane.getBoundingClientRect().height - 90);
        },
        onDrag: (ev) => {
          const nextH = Math.max(60, Math.min(maxH, startH + (ev.clientY - startY)));
          state.gitMetaHeightPx = Math.round(nextH);
          metaScrollBox.style.height = state.gitMetaHeightPx + "px";
          localStorage.setItem("gleam_ide_git_meta_h", String(state.gitMetaHeightPx));
        },
        onDoubleClick: () => {
          state.gitMetaHeightPx = 195;
          metaScrollBox.style.height = "195px";
          localStorage.setItem("gleam_ide_git_meta_h", "195");
        },
      });
    }

    // 5. Wire Changed Files Sidebar Collapse/Expand & Restore Graph buttons
    $("btnToggleFilesSidebar").onclick = () => {
      state.gitFilesPaneCollapsed = !state.gitFilesPaneCollapsed;
      localStorage.setItem("gleam_ide_git_files_collapsed", state.gitFilesPaneCollapsed ? "1" : "0");
      renderGitCommitInspectorOnly(g);
    };
    const btnRestoreGraph = $("btnRestoreGraphFromDiff");
    if (btnRestoreGraph) {
      btnRestoreGraph.onclick = () => {
        state.gitPaneZoom = "split";
        renderGitCenterView();
      };
    }

    // 6. Wire Side-by-Side Diff "Before <-> After" Column Ratio Resizer!
    diffPane.querySelectorAll(".git-diff-col-resizer").forEach((handle) => {
      const tbl = handle.closest("table");
      if (!tbl) return;
      bindPointerSash(handle, {
        getAxis: () => "col",
        onStart: (e) => e.stopPropagation(),
        onDrag: (ev) => {
          const rect = tbl.getBoundingClientRect();
          const codeWidth = Math.max(200, rect.width - 128);
          const relX = ev.clientX - (rect.left + 64);
          const pct = Math.max(15, Math.min(85, (relX / codeWidth) * 100));
          state.gitDiffBeforePct = Math.round(pct * 10) / 10;
          const after = Math.round((100 - state.gitDiffBeforePct) * 10) / 10;
          diffPane.querySelectorAll("col.git-col-before").forEach((c) => {
            c.style.width = `calc((100% - 128px) * ${state.gitDiffBeforePct / 100})`;
          });
          diffPane.querySelectorAll("col.git-col-after").forEach((c) => {
            c.style.width = `calc((100% - 128px) * ${after / 100})`;
          });
          localStorage.setItem("gleam_ide_git_diff_split", String(state.gitDiffBeforePct));
        },
        onDoubleClick: (e) => {
          e.stopPropagation();
          state.gitDiffBeforePct = 50;
          localStorage.setItem("gleam_ide_git_diff_split", "50");
          renderGitCommitInspectorOnly(g);
        },
      });
    });

    // Hunk jump navigation inside #gitDiffScrollPane
    const jumpDiffHunk = (dir) => {
      const hunkRows = Array.from(diffPane.querySelectorAll("[data-hunk-row]"));
      if (hunkRows.length === 0) return;
      const paneRect = diffPane.getBoundingClientRect();
      const curTop = diffPane.scrollTop;
      const offsets = hunkRows.map((el) => {
        const r = el.getBoundingClientRect();
        return curTop + (r.top - paneRect.top) - 44;
      });
      let target = offsets[0];
      if (dir > 0) {
        target = offsets.find((y) => y > curTop + 12) ?? offsets[0];
      } else {
        for (let i = offsets.length - 1; i >= 0; i--) {
          if (offsets[i] < curTop - 12) {
            target = offsets[i];
            break;
          }
        }
      }
      diffPane.scrollTo({ top: Math.max(0, target), behavior: "smooth" });
    };
    $("btnPrevDiffHunk").onclick = () => jumpDiffHunk(-1);
    $("btnNextDiffHunk").onclick = () => jumpDiffHunk(1);
    $("btnDiffScrollTop").onclick = () => diffPane.scrollTo({ top: 0, behavior: "smooth" });

    // Bind Commit Actions
    const btnCopySha = $("btnCopyCommitSha");
    if (btnCopySha) {
      btnCopySha.onclick = () => {
        navigator.clipboard?.writeText(detail.fullHash || detail.hash || "");
        toast(`コミットハッシュをコピーしました: ${detail.fullHash || detail.hash}`);
      };
    }
    const btnBrFrom = $("btnBranchFromCommit");
    if (btnBrFrom) btnBrFrom.onclick = () => promptNewBranchModal(detail.fullHash || detail.hash);

    const btnTag = $("btnTagCommit");
    if (btnTag) {
      btnTag.onclick = async () => {
        const tagName = await askInputModal({
          title: `🏷 コミット ${(detail.hash || "").slice(0, 8)} にタグを追加`,
          label: "作成するタグ名 (例: v0.2.0):",
          defaultValue: "",
          placeholder: "v0.2.0",
        });
        if (!tagName) return;
        const msg = await askInputModal({
          title: "🏷 タグ注釈メッセージ (任意)",
          label: "注釈付きタグにする場合はメッセージを入力 (空欄で軽量タグ):",
          defaultValue: "",
          placeholder: "Release v0.2.0",
        });
        if (msg === null) return;
        try {
          await api("/api/git/tag", {
            body: { action: "create", name: tagName, target: detail.fullHash || detail.hash, message: msg },
          });
          await refreshGitAndWorkspace({ reloadHistory: true, preferredHash: detail.fullHash || detail.hash });
          toast(`タグ '${tagName}' を作成しました`);
        } catch (err) {
          toast("タグ作成失敗: " + err.message);
        }
      };
    }

    const btnRevert = $("btnRevertCommit");
    if (btnRevert) {
      btnRevert.onclick = async () => {
        const ok = await askConfirmModal({
          title: "↩ コミットの打ち消し (git revert)",
          message: `コミット [${detail.hash}] "${detail.subject}" の変更内容を打ち消す新しいコミットを作成しますか？`,
          okLabel: "Revert を実行",
          danger: true,
        });
        if (!ok) return;
        try {
          const res = await api("/api/git/revert", { body: { hash: detail.fullHash || detail.hash } });
          state.gitLastOpLog = `[git revert ${detail.hash}]\n${res.output || ""}`;
          await refreshGitAndWorkspace({ reloadHistory: true, preferredHash: "" });
          toast(`コミット ${detail.hash} を Revert しました`);
        } catch (err) {
          toast("Revert 失敗: " + err.message);
        }
      };
    }

    const btnFocusSide = $("btnFocusCommitSidebar");
    if (btnFocusSide) {
      btnFocusSide.onclick = () => {
        activateSidebar("git");
        $("gitCommitMsg")?.focus();
      };
    }

    sidePane.querySelectorAll(".git-parent-jump").forEach((btn) => {
      btn.onclick = () => selectGitCommitFast(btn.dataset.parent, { scrollActiveIntoView: true });
    });

    // Clicking a file in Changed Files Tree loads & renders ONLY that single file's diff in <10ms!
    sidePane.querySelectorAll(".git-changed-file-item").forEach((row) => {
      row.onclick = () => {
        const fpath = row.dataset.fpath;
        if (!fpath || state.gitFilterFile === fpath) return;
        state.gitSnapshotPreview = null;
        selectAndLoadSingleCommitFileDiff(detail, fpath, () => renderGitCommitInspectorOnly(g));
      };
    });

    const btnPrevFile = $("btnPrevChangedFile");
    if (btnPrevFile) {
      btnPrevFile.onclick = () => {
        if (activeIdx > 0 && files[activeIdx - 1]) {
          state.gitSnapshotPreview = null;
          selectAndLoadSingleCommitFileDiff(detail, files[activeIdx - 1].path, () => renderGitCommitInspectorOnly(g));
        }
      };
    }
    const btnNextFile = $("btnNextChangedFile");
    if (btnNextFile) {
      btnNextFile.onclick = () => {
        if (activeIdx >= 0 && activeIdx < files.length - 1 && files[activeIdx + 1]) {
          state.gitSnapshotPreview = null;
          selectAndLoadSingleCommitFileDiff(detail, files[activeIdx + 1].path, () => renderGitCommitInspectorOnly(g));
        }
      };
    }

    const btnMoreRows = $("btnShowMoreDiffRows");
    if (btnMoreRows) {
      btnMoreRows.onclick = () => {
        state.gitDiffMaxRows = (state.gitDiffMaxRows || 320) + 400;
        renderGitCommitInspectorOnly(g);
      };
    }

    const btnCopySnap = $("btnCopySnapshotCode");
    if (btnCopySnap) {
      btnCopySnap.onclick = () => {
        navigator.clipboard?.writeText(state.gitSnapshotPreview?.content || "");
        toast("コミット時点のソースコードをコピーしました");
      };
    }
    const btnOpenFromSnap = $("btnOpenCurrentFromSnap");
    if (btnOpenFromSnap) {
      btnOpenFromSnap.onclick = () => {
        if (state.gitSnapshotPreview?.path) openFile(state.gitSnapshotPreview.path);
      };
    }
    const btnCloseSnap = $("btnCloseSnapshotCard");
    if (btnCloseSnap) {
      btnCloseSnap.onclick = () => {
        state.gitSnapshotPreview = null;
        renderGitCommitInspectorOnly(g);
      };
    }

    diffPane.querySelectorAll(".git-btn-file-at").forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        showHistoricalFileSnapshot(detail.fullHash || detail.hash, btn.dataset.fpath);
      };
    });

    diffPane.querySelectorAll(".git-btn-open-cur").forEach((btn) => {
      btn.onclick = (e) => {
        e.stopPropagation();
        openFile(btn.dataset.fpath);
      };
    });
  }

  function highlightLineBlock(content, ext) {
    const MAX_SNAP_LINES = 380;
    const allLines = (content || "").replace(/\r\n/g, "\n").split("\n");
    const sliced = allLines.slice(0, MAX_SNAP_LINES).map((ln) => highlightLine(ln, ext));
    if (allLines.length > MAX_SNAP_LINES) {
      sliced.push(`<span class="tok-comment">// ... (高速表示のため先頭 ${MAX_SNAP_LINES} / ${allLines.length} 行のみプレビュー表示中 — 全文は「現在のファイルを開く」から確認できます)</span>`);
    }
    return sliced.join("\n");
  }

  function renderGitBranchesSubtab(bodyEl, g) {
    const localBranches = g.branchDetails?.length
      ? g.branchDetails
      : (g.branches || []).map((b) => ({ name: b, isCurrent: b === g.branch }));
    const remoteBranches = g.remoteBranches || [];

    const baseOpts = [
      `<option value="">現在の HEAD (${escapeHTML(g.branch || "HEAD")})</option>`,
      ...localBranches.map((b) => `<option value="${escapeHTML(b.name)}">🌿 ${escapeHTML(b.name)}</option>`),
      ...remoteBranches.map((rb) => `<option value="${escapeHTML(rb.name)}">🌐 ${escapeHTML(rb.name)}</option>`),
      ...(g.tags || []).map((t) => `<option value="${escapeHTML(t.name)}">🏷 tag: ${escapeHTML(t.name)}</option>`),
    ].join("");

    bodyEl.innerHTML = `
      <div class="git-mgmt-page">
        <div class="git-mgmt-card">
          <h3>🌿 新規ブランチを作成して切り替え</h3>
          <div class="git-form-inline">
            <input type="text" id="gitNewBrNameInput" class="ide-input" style="min-width:240px;flex:1" placeholder="新しいブランチ名 (例: feature/gleam-actor)" />
            <label style="font-size:12px;color:var(--text-muted)">作成元:</label>
            <select id="gitNewBrBaseSelect" class="ide-select">${baseOpts}</select>
            <button class="fmb-btn primary" id="btnCreateBranchExec">+ 作成してチェックアウト</button>
          </div>
        </div>

        <div class="git-mgmt-card">
          <h3>📌 ローカルブランチ一覧 (${localBranches.length})</h3>
          ${localBranches.map((b) => `
            <div class="git-list-row" style="${b.isCurrent ? "border-color:var(--accent)" : ""}">
              <div style="display:flex;flex-direction:column;gap:3px;min-width:0;flex:1">
                <div style="display:flex;align-items:center;flex-wrap:wrap;gap:8px">
                  <strong style="font-family:var(--editor-font);font-size:13px">${b.isCurrent ? "✓ " : "🌿 "}${escapeHTML(b.name)}</strong>
                  ${b.isCurrent ? `<span class="json-badge-ok" style="font-size:10.5px;padding:1px 7px">現在のブランチ</span>` : ""}
                  ${b.upstream ? `<span class="sfv-pill">🌐 ${escapeHTML(b.upstream)}${b.trackInfo ? ` (${escapeHTML(b.trackInfo)})` : ""}</span>` : ""}
                </div>
                ${b.lastHash || b.lastCommit ? `
                  <div style="font-size:11.5px;color:var(--text-muted)">
                    ${b.lastHash ? `<span class="git-hash-pill">${escapeHTML(b.lastHash)}</span> ` : ""}
                    ${escapeHTML(b.lastCommit || "")}
                    ${b.lastDate ? ` <span style="color:var(--text-dim)">(${escapeHTML(b.lastDate)})</span>` : ""}
                  </div>
                ` : ""}
              </div>
              <div class="git-form-inline">
                <button class="fmb-btn git-br-log" data-br="${escapeHTML(b.name)}">📜 履歴</button>
                ${!b.isCurrent ? `<button class="fmb-btn primary git-br-checkout" data-br="${escapeHTML(b.name)}">切替 (Checkout)</button>` : ""}
                ${!b.isCurrent ? `<button class="fmb-btn git-br-merge" data-br="${escapeHTML(b.name)}" title="'${escapeHTML(b.name)}' を現在の '${escapeHTML(g.branch)}' にマージ">現在のブランチへマージ</button>` : ""}
                <button class="fmb-btn git-br-push" data-br="${escapeHTML(b.name)}">⬆ Push</button>
                <button class="fmb-btn git-br-rename" data-br="${escapeHTML(b.name)}">名前変更</button>
                ${!b.isCurrent ? `<button class="fmb-btn git-br-delete" data-br="${escapeHTML(b.name)}">🗑 削除</button>` : ""}
              </div>
            </div>
          `).join("")}
        </div>

        <div class="git-mgmt-card">
          <h3>
            <span>🌐 リモート追跡ブランチ一覧 (${remoteBranches.length})</span>
            <button class="fmb-btn" id="btnFetchRemoteBranches">↻ Fetch で最新化</button>
          </h3>
          ${remoteBranches.length === 0
            ? `<div style="font-size:12px;color:var(--text-muted)">リモート追跡ブランチはまだありません。「リモート &amp; Push / Pull」タブで origin を追加して Fetch または Push してください。</div>`
            : remoteBranches.map((rb) => `
              <div class="git-list-row">
                <div style="display:flex;flex-direction:column;gap:3px;min-width:0;flex:1">
                  <div style="display:flex;align-items:center;gap:8px">
                    <strong style="font-family:var(--editor-font)">🌐 ${escapeHTML(rb.name)}</strong>
                    ${rb.lastHash ? `<span class="git-hash-pill">${escapeHTML(rb.lastHash)}</span>` : ""}
                  </div>
                  <div style="font-size:11.5px;color:var(--text-muted)">${escapeHTML(rb.lastCommit || "")} ${rb.lastDate ? `(${escapeHTML(rb.lastDate)})` : ""}</div>
                </div>
                <div class="git-form-inline">
                  <button class="fmb-btn git-br-log" data-br="${escapeHTML(rb.name)}">📜 履歴</button>
                  <button class="fmb-btn primary git-br-checkout" data-br="${escapeHTML(rb.name)}">ローカルへチェックアウトして追跡</button>
                  <button class="fmb-btn git-br-merge" data-br="${escapeHTML(rb.name)}">現在のブランチへマージ</button>
                </div>
              </div>
            `).join("")}
        </div>
      </div>
    `;

    $("btnCreateBranchExec").onclick = async () => {
      const name = $("gitNewBrNameInput").value.trim();
      const base = $("gitNewBrBaseSelect").value;
      if (!name) {
        toast("新しいブランチ名を入力してください");
        $("gitNewBrNameInput").focus();
        return;
      }
      try {
        await api("/api/git/checkout", { body: { branch: name, create: true, startPoint: base } });
        await refreshGitAndWorkspace({ reloadHistory: true });
        renderGitCenterView();
        toast(`新規ブランチ '${name}' を作成して切り替えました`);
      } catch (err) {
        toast("ブランチ作成失敗: " + err.message);
      }
    };
    $("gitNewBrNameInput").onkeydown = (e) => {
      if (e.key === "Enter") $("btnCreateBranchExec").click();
    };
    $("btnFetchRemoteBranches").onclick = () => runGitQuickSync("fetch");

    bodyEl.querySelectorAll(".git-br-log").forEach((btn) => {
      btn.onclick = async () => {
        state.gitLogRef = btn.dataset.br;
        state.gitSubtab = "history";
        await loadGitHistoryData("");
        renderGitCenterView();
      };
    });

    bodyEl.querySelectorAll(".git-br-checkout").forEach((btn) => {
      btn.onclick = async () => {
        try {
          await api("/api/git/checkout", { body: { branch: btn.dataset.br, create: false } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`ブランチ '${btn.dataset.br}' に切り替えました`);
        } catch (err) {
          toast("チェックアウト失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-br-merge").forEach((btn) => {
      btn.onclick = async () => {
        const srcBr = btn.dataset.br;
        const ok = await askConfirmModal({
          title: "🌿 ブランチのマージ (git merge)",
          message: `ブランチ '${srcBr}' の変更を現在のブランチ '${g.branch}' にマージしますか？`,
          okLabel: "マージを実行",
        });
        if (!ok) return;
        try {
          const res = await api("/api/git/branch", { body: { action: "merge", branch: srcBr } });
          state.gitLastOpLog = `[git merge ${srcBr}]\n${res.output || ""}`;
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`'${srcBr}' を '${g.branch}' にマージしました`);
        } catch (err) {
          toast("マージ失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-br-push").forEach((btn) => {
      btn.onclick = () => runGitQuickSync("push", { branch: btn.dataset.br, setUpstream: true });
    });

    bodyEl.querySelectorAll(".git-br-rename").forEach((btn) => {
      btn.onclick = async () => {
        const oldName = btn.dataset.br;
        const newName = await askInputModal({
          title: "🌿 ブランチ名の変更",
          label: `'${oldName}' の新しいブランチ名:`,
          defaultValue: oldName,
        });
        if (!newName || newName === oldName) return;
        try {
          await api("/api/git/branch", { body: { action: "rename", branch: oldName, newName } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`ブランチ名を '${newName}' に変更しました`);
        } catch (err) {
          toast("名前変更失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-br-delete").forEach((btn) => {
      btn.onclick = async () => {
        const target = btn.dataset.br;
        const ok = await askConfirmModal({
          title: "🗑 ブランチの削除",
          message: `ローカルブランチ '${target}' を削除しますか？`,
          okLabel: "削除する",
          danger: true,
        });
        if (!ok) return;
        try {
          await api("/api/git/branch", { body: { action: "delete", branch: target, force: false } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`ブランチ '${target}' を削除しました`);
        } catch (err) {
          const forceOk = await askConfirmModal({
            title: "⚠ 未マージブランチの強制削除 (-D)",
            message: `${err.message}\n\n強制削除 (git branch -D ${target}) を実行しますか？`,
            okLabel: "強制削除 (-D)",
            danger: true,
          });
          if (!forceOk) return;
          try {
            await api("/api/git/branch", { body: { action: "delete", branch: target, force: true } });
            await refreshGitAndWorkspace({ reloadHistory: true });
            renderGitCenterView();
            toast(`ブランチ '${target}' を強制削除しました`);
          } catch (err2) {
            toast("削除失敗: " + err2.message);
          }
        }
      };
    });
  }

  function renderGitRemotesSubtab(bodyEl, g) {
    const remotes = g.remotes || [];
    const remoteOpts = remotes.length
      ? remotes.map((r) => `<option value="${escapeHTML(r.name)}">${escapeHTML(r.name)} (${escapeHTML(r.pushUrl || r.fetchUrl)})</option>`).join("")
      : `<option value="">(先に下からリモートを追加してください)</option>`;
    const branchOpts = (g.branches || [g.branch || "main"])
      .map((b) => `<option value="${escapeHTML(b)}" ${b === g.branch ? "selected" : ""}>${escapeHTML(b)}</option>`)
      .join("");

    bodyEl.innerHTML = `
      <div class="git-mgmt-page">
        <div class="git-mgmt-card">
          <h3>⇄ GUI リモート同期 (Fetch / Pull / Push)</h3>
          <div class="git-form-inline">
            <label style="font-size:12px;color:var(--text-muted)">対象リモート:</label>
            <select id="gitSyncRemoteSel" class="ide-select">${remoteOpts}</select>
            <label style="font-size:12px;color:var(--text-muted)">ブランチ:</label>
            <select id="gitSyncBranchSel" class="ide-select">${branchOpts}</select>
          </div>
          <div class="git-form-inline" style="font-size:12px;color:var(--text-muted);gap:16px">
            <label style="display:flex;align-items:center;gap:5px;cursor:pointer">
              <input type="checkbox" id="chkPullRebase" />
              <span>Pull 時に Rebase (--rebase)</span>
            </label>
            <label style="display:flex;align-items:center;gap:5px;cursor:pointer">
              <input type="checkbox" id="chkPushSetUpstream" ${!g.repo?.upstream ? "checked" : ""} />
              <span>Push 時に上流追跡を設定 (-u)</span>
            </label>
            <label style="display:flex;align-items:center;gap:5px;cursor:pointer">
              <input type="checkbox" id="chkPushTags" />
              <span>タグも一緒に送信 (--tags)</span>
            </label>
          </div>
          <div class="git-form-inline">
            <button class="fmb-btn" id="btnExecFetch">↻ Fetch (最新情報を取得)</button>
            <button class="fmb-btn" id="btnExecPull">⬇ Pull (リモートから取得・統合)</button>
            <button class="fmb-btn primary" id="btnExecPush">⬆ Push (リモートへ送信)</button>
          </div>
        </div>

        <div class="git-mgmt-card">
          <h3>🌐 登録済みリモート一覧 (${remotes.length})</h3>
          ${remotes.length === 0
            ? `<div style="font-size:12px;color:var(--text-muted)">まだリモートリポジトリが登録されていません。下のフォームから <code>origin</code> 等を追加してください。</div>`
            : remotes.map((rm) => `
              <div class="git-list-row">
                <div style="display:flex;flex-direction:column;gap:3px;min-width:0;flex:1">
                  <strong style="font-size:13px">🌐 ${escapeHTML(rm.name)}</strong>
                  <div style="font-family:var(--editor-font);font-size:11.5px;color:var(--text-muted);word-break:break-all">Fetch: ${escapeHTML(rm.fetchUrl)}</div>
                  ${rm.pushUrl && rm.pushUrl !== rm.fetchUrl ? `<div style="font-family:var(--editor-font);font-size:11.5px;color:var(--text-muted);word-break:break-all">Push : ${escapeHTML(rm.pushUrl)}</div>` : ""}
                </div>
                <div class="git-form-inline">
                  <button class="fmb-btn git-rm-fetch" data-rm="${escapeHTML(rm.name)}">↻ Fetch</button>
                  <button class="fmb-btn git-rm-seturl" data-rm="${escapeHTML(rm.name)}" data-url="${escapeHTML(rm.pushUrl || rm.fetchUrl)}">URL 変更</button>
                  <button class="fmb-btn git-rm-rename" data-rm="${escapeHTML(rm.name)}">名前変更</button>
                  <button class="fmb-btn git-rm-remove" data-rm="${escapeHTML(rm.name)}">🗑 削除</button>
                </div>
              </div>
            `).join("")}

          <div style="padding-top:8px;border-top:1px solid var(--border);display:flex;flex-direction:column;gap:8px">
            <div style="font-size:12px;font-weight:600">+ 新しいリモートを追加 (git remote add)</div>
            <div class="git-form-inline">
              <input type="text" id="gitAddRemoteName" class="ide-input" style="width:140px" value="${remotes.some((r) => r.name === "origin") ? "upstream" : "origin"}" placeholder="リモート名 (origin)" />
              <input type="text" id="gitAddRemoteUrl" class="ide-input" style="flex:1;min-width:240px" placeholder="リモート URL (例: https://github.com/user/repo.git またはローカルベアリポジトリパス)" />
              <button class="fmb-btn primary" id="btnAddRemoteExec">+ リモートを追加</button>
            </div>
          </div>
        </div>

        <div class="git-mgmt-card">
          <h3>
            <span>🖥 Git 通信・操作ログ</span>
            ${state.gitLastOpLog ? `<button class="fmb-btn" id="btnClearGitOpLog">クリア</button>` : ""}
          </h3>
          <div class="git-log-output">${escapeHTML(state.gitLastOpLog || "(Fetch / Pull / Push / Commit などの実行結果ログがここに表示されます)")}</div>
        </div>
      </div>
    `;

    $("btnExecFetch").onclick = () => runGitQuickSync("fetch", { remote: $("gitSyncRemoteSel").value });
    $("btnExecPull").onclick = () => runGitQuickSync("pull", {
      remote: $("gitSyncRemoteSel").value,
      branch: $("gitSyncBranchSel").value,
      rebase: $("chkPullRebase").checked,
    });
    $("btnExecPush").onclick = () => runGitQuickSync("push", {
      remote: $("gitSyncRemoteSel").value,
      branch: $("gitSyncBranchSel").value,
      setUpstream: $("chkPushSetUpstream").checked,
      pushTags: $("chkPushTags").checked,
    });

    $("btnAddRemoteExec").onclick = async () => {
      const name = $("gitAddRemoteName").value.trim();
      const url = $("gitAddRemoteUrl").value.trim();
      if (!name || !url) {
        toast("リモート名と URL を入力してください");
        return;
      }
      try {
        const res = await api("/api/git/remote", { body: { action: "add", name, url } });
        state.git = res.git;
        state.gitLastOpLog = `[git remote add ${name} ${url}]\n${res.output || "追加完了"}`;
        renderGitPanel();
        renderGitCenterView();
        toast(`リモート '${name}' を追加しました`);
      } catch (err) {
        toast("リモート追加エラー: " + err.message);
      }
    };

    const btnClearLog = $("btnClearGitOpLog");
    if (btnClearLog) {
      btnClearLog.onclick = () => {
        state.gitLastOpLog = "";
        renderGitCenterView();
      };
    }

    bodyEl.querySelectorAll(".git-rm-fetch").forEach((btn) => {
      btn.onclick = () => runGitQuickSync("fetch", { remote: btn.dataset.rm });
    });

    bodyEl.querySelectorAll(".git-rm-seturl").forEach((btn) => {
      btn.onclick = async () => {
        const rm = btn.dataset.rm;
        const url = await askInputModal({
          title: `🌐 リモート '${rm}' の URL 変更`,
          label: "新しいリモート URL を入力:",
          defaultValue: btn.dataset.url || "",
        });
        if (!url) return;
        try {
          const res = await api("/api/git/remote", { body: { action: "set-url", name: rm, url } });
          state.git = res.git;
          renderGitPanel();
          renderGitCenterView();
          toast(`リモート '${rm}' の URL を更新しました`);
        } catch (err) {
          toast("URL 変更エラー: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-rm-rename").forEach((btn) => {
      btn.onclick = async () => {
        const rm = btn.dataset.rm;
        const newName = await askInputModal({
          title: "🌐 リモート名の変更",
          label: `'${rm}' の新しい名前:`,
          defaultValue: rm,
        });
        if (!newName || newName === rm) return;
        try {
          const res = await api("/api/git/remote", { body: { action: "rename", name: rm, newName } });
          state.git = res.git;
          renderGitPanel();
          renderGitCenterView();
          toast(`リモート名を '${newName}' に変更しました`);
        } catch (err) {
          toast("リモート名変更エラー: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-rm-remove").forEach((btn) => {
      btn.onclick = async () => {
        const rm = btn.dataset.rm;
        const ok = await askConfirmModal({
          title: "🗑 リモートの削除",
          message: `リモート設定 '${rm}' をこのレポジトリから削除しますか？`,
          okLabel: "削除する",
          danger: true,
        });
        if (!ok) return;
        try {
          const res = await api("/api/git/remote", { body: { action: "remove", name: rm } });
          state.git = res.git;
          renderGitPanel();
          renderGitCenterView();
          toast(`リモート '${rm}' を削除しました`);
        } catch (err) {
          toast("削除エラー: " + err.message);
        }
      };
    });
  }

  function renderGitRepoSubtab(bodyEl, g) {
    const stashes = g.stashes || [];
    const tags = g.tags || [];

    bodyEl.innerHTML = `
      <div class="git-mgmt-page">
        <div class="git-mgmt-card">
          <h3>
            <span>🏛 Git レポジトリ情報 &amp; コミット署名者設定</span>
            <div class="git-form-inline">
              <button class="fmb-btn" id="btnRepoRevealExplorer">📂 エクスプローラーで開く</button>
              <button class="fmb-btn" id="btnRepoCloneAnother">📥 別リポジトリを Clone して開く...</button>
            </div>
          </h3>
          <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:8px;font-size:12px">
            <div class="pe-kv-box">
              <span class="pe-kv-label">レポジトリ名</span>
              <span class="pe-kv-val">${escapeHTML(g.repo?.name || "-")}</span>
            </div>
            <div class="pe-kv-box">
              <span class="pe-kv-label">レポジトリ ルートディレクトリ</span>
              <span class="pe-kv-val" title="${escapeHTML(g.repo?.rootDir || "")}">${escapeHTML(g.repo?.rootDir || state.workspaceDir)}</span>
            </div>
            <div class="pe-kv-box">
              <span class="pe-kv-label">現在の HEAD SHA</span>
              <span class="pe-kv-val">${escapeHTML(g.repo?.headFullHash || g.repo?.headHash || "(未コミット)")}</span>
            </div>
            <div class="pe-kv-box">
              <span class="pe-kv-label">総コミット数 / Git エンジン</span>
              <span class="pe-kv-val">${g.repo?.totalCommits || 0} commits · ${escapeHTML(g.gitVersion || "git")}</span>
            </div>
          </div>

          <div style="padding-top:8px;border-top:1px solid var(--border);display:flex;flex-direction:column;gap:8px">
            <div style="font-size:12px;font-weight:600">👤 このレポジトリの Git Author 設定 (git config user.name / user.email)</div>
            <div class="git-form-inline">
              <input type="text" id="gitCfgUserName" class="ide-input" style="min-width:190px;flex:1" value="${escapeHTML(g.repo?.userName || "")}" placeholder="user.name (例: Gleam Developer)" />
              <input type="text" id="gitCfgUserEmail" class="ide-input" style="min-width:220px;flex:1" value="${escapeHTML(g.repo?.userEmail || "")}" placeholder="user.email (例: dev@example.com)" />
              <button class="fmb-btn primary" id="btnSaveGitUserCfg">💾 設定を保存</button>
            </div>
          </div>
        </div>

        <div class="git-mgmt-card">
          <h3>📦 Stash (作業変更の一時退避: ${stashes.length})</h3>
          <div class="git-form-inline">
            <input type="text" id="gitStashMsgInput" class="ide-input" style="flex:1;min-width:220px" placeholder="Stash メモ (例: WIP: BEAM アクター調整中)" />
            <label style="display:flex;align-items:center;gap:5px;font-size:12px;color:var(--text-muted);cursor:pointer">
              <input type="checkbox" id="chkStashUntracked" checked />
              <span>未追跡ファイルも含める (-u)</span>
            </label>
            <button class="fmb-btn primary" id="btnStashPushExec">📦 現在の変更を Stash</button>
          </div>
          ${stashes.length === 0
            ? `<div style="font-size:12px;color:var(--text-muted)">現在退避されている Stash はありません。</div>`
            : stashes.map((st) => `
              <div class="git-list-row">
                <div style="display:flex;flex-direction:column;gap:2px;min-width:0;flex:1">
                  <div style="display:flex;align-items:center;gap:8px">
                    <span class="git-hash-pill">${escapeHTML(st.ref)}</span>
                    <strong>${escapeHTML(st.message || "(no message)")}</strong>
                  </div>
                  <div style="font-size:11px;color:var(--text-muted)">ブランチ: ${escapeHTML(st.branch || "-")} · ${escapeHTML(st.date || "")}</div>
                </div>
                <div class="git-form-inline">
                  <button class="fmb-btn git-stash-show" data-ref="${escapeHTML(st.ref)}">差分を表示</button>
                  <button class="fmb-btn primary git-stash-pop" data-ref="${escapeHTML(st.ref)}">Pop (復元して削除)</button>
                  <button class="fmb-btn git-stash-apply" data-ref="${escapeHTML(st.ref)}">Apply (残したまま復元)</button>
                  <button class="fmb-btn git-stash-drop" data-ref="${escapeHTML(st.ref)}">🗑 Drop</button>
                </div>
              </div>
            `).join("")}
          <div id="gitStashDiffBox"></div>
        </div>

        <div class="git-mgmt-card">
          <h3>🏷 タグ管理 (${tags.length})</h3>
          <div class="git-form-inline">
            <input type="text" id="gitTagNameInput" class="ide-input" style="width:150px" placeholder="タグ名 (例: v0.1.0)" />
            <input type="text" id="gitTagTargetInput" class="ide-input" style="width:160px" placeholder="対象 (空欄で HEAD)" />
            <input type="text" id="gitTagMsgInput" class="ide-input" style="flex:1;min-width:190px" placeholder="注釈メッセージ (任意)" />
            <button class="fmb-btn primary" id="btnCreateTagExec">+ タグ作成</button>
            ${tags.length > 0 ? `<button class="fmb-btn" id="btnPushAllTags">⬆ タグをリモートへ Push</button>` : ""}
          </div>
          ${tags.length === 0
            ? `<div style="font-size:12px;color:var(--text-muted)">まだタグは作成されていません。</div>`
            : tags.map((tg) => `
              <div class="git-list-row">
                <div style="display:flex;align-items:center;flex-wrap:wrap;gap:8px;min-width:0;flex:1">
                  <span class="git-ref-tag tag">🏷 ${escapeHTML(tg.name)}</span>
                  ${tg.hash ? `<span class="git-hash-pill">${escapeHTML(tg.hash)}</span>` : ""}
                  <span style="color:var(--text-muted)">${escapeHTML(tg.subject || "")}</span>
                  ${tg.date ? `<span style="color:var(--text-dim);font-size:11px">(${escapeHTML(tg.date)})</span>` : ""}
                </div>
                <div class="git-form-inline">
                  <button class="fmb-btn git-tag-inspect" data-tag="${escapeHTML(tg.name)}">📜 コミット差分を表示</button>
                  <button class="fmb-btn git-tag-del" data-tag="${escapeHTML(tg.name)}">🗑 削除</button>
                </div>
              </div>
            `).join("")}
        </div>
      </div>
    `;

    $("btnRepoRevealExplorer").onclick = () => revealInExplorer("");
    $("btnRepoCloneAnother").onclick = () => promptGitCloneModal();

    $("btnSaveGitUserCfg").onclick = async () => {
      const userName = $("gitCfgUserName").value.trim();
      const userEmail = $("gitCfgUserEmail").value.trim();
      try {
        const res = await api("/api/git/config", { body: { userName, userEmail } });
        state.git = res.git;
        renderGitPanel();
        renderGitCenterView();
        toast("Git ユーザー設定 (user.name / user.email) を保存しました");
      } catch (err) {
        toast("設定保存失敗: " + err.message);
      }
    };

    $("btnStashPushExec").onclick = async () => {
      if ((g.changes || []).length === 0) {
        toast("退避する変更がありません");
        return;
      }
      try {
        await api("/api/git/stash", {
          body: {
            action: "push",
            message: $("gitStashMsgInput").value.trim(),
            includeUntracked: $("chkStashUntracked").checked,
          },
        });
        await refreshGitAndWorkspace({ reloadHistory: true });
        renderGitCenterView();
        toast("変更を Stash に退避しました");
      } catch (err) {
        toast("Stash エラー: " + err.message);
      }
    };

    bodyEl.querySelectorAll(".git-stash-show").forEach((btn) => {
      btn.onclick = async () => {
        try {
          const res = await api("/api/git/stash", { body: { action: "show", ref: btn.dataset.ref } });
          $("gitStashDiffBox").innerHTML = `
            <div class="git-diff-file-card" style="margin-top:6px">
              <div class="git-diff-file-hdr">
                <strong>📦 ${escapeHTML(btn.dataset.ref)} の退避コード差分</strong>
              </div>
              ${renderParsedDiffHTML(res.output || "", state.gitDiffMode)}
            </div>
          `;
        } catch (err) {
          toast("Stash 差分取得失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-stash-pop").forEach((btn) => {
      btn.onclick = async () => {
        try {
          await api("/api/git/stash", { body: { action: "pop", ref: btn.dataset.ref } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`${btn.dataset.ref} を復元 (Pop) しました`);
        } catch (err) {
          toast("Stash Pop 失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-stash-apply").forEach((btn) => {
      btn.onclick = async () => {
        try {
          await api("/api/git/stash", { body: { action: "apply", ref: btn.dataset.ref } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`${btn.dataset.ref} を適用 (Apply) しました`);
        } catch (err) {
          toast("Stash Apply 失敗: " + err.message);
        }
      };
    });

    bodyEl.querySelectorAll(".git-stash-drop").forEach((btn) => {
      btn.onclick = async () => {
        const ok = await askConfirmModal({
          title: "🗑 Stash の削除",
          message: `'${btn.dataset.ref}' を完全に破棄しますか？`,
          okLabel: "破棄する",
          danger: true,
        });
        if (!ok) return;
        try {
          await api("/api/git/stash", { body: { action: "drop", ref: btn.dataset.ref } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`${btn.dataset.ref} を削除しました`);
        } catch (err) {
          toast("Stash 削除失敗: " + err.message);
        }
      };
    });

    $("btnCreateTagExec").onclick = async () => {
      const name = $("gitTagNameInput").value.trim();
      const target = $("gitTagTargetInput").value.trim();
      const message = $("gitTagMsgInput").value.trim();
      if (!name) {
        toast("タグ名を入力してください");
        $("gitTagNameInput").focus();
        return;
      }
      try {
        await api("/api/git/tag", { body: { action: "create", name, target, message } });
        await refreshGitAndWorkspace({ reloadHistory: true });
        renderGitCenterView();
        toast(`タグ '${name}' を作成しました`);
      } catch (err) {
        toast("タグ作成失敗: " + err.message);
      }
    };

    const btnPushTags = $("btnPushAllTags");
    if (btnPushTags) {
      btnPushTags.onclick = () => runGitQuickSync("push", { pushTags: true });
    }

    bodyEl.querySelectorAll(".git-tag-inspect").forEach((btn) => {
      btn.onclick = async () => {
        state.gitSubtab = "history";
        await loadGitHistoryData(btn.dataset.tag);
        renderGitCenterView();
      };
    });

    bodyEl.querySelectorAll(".git-tag-del").forEach((btn) => {
      btn.onclick = async () => {
        const tg = btn.dataset.tag;
        const ok = await askConfirmModal({
          title: "🗑 タグの削除",
          message: `ローカルタグ '${tg}' を削除しますか？`,
          okLabel: "削除する",
          danger: true,
        });
        if (!ok) return;
        try {
          await api("/api/git/tag", { body: { action: "delete", name: tg } });
          await refreshGitAndWorkspace({ reloadHistory: true });
          renderGitCenterView();
          toast(`タグ '${tg}' を削除しました`);
        } catch (err) {
          toast("タグ削除失敗: " + err.message);
        }
      };
    });
  }

  // ==================== DUAL-PANE SIDE-BY-SIDE SPLIT EDITOR (LEFT = FILE B / RIGHT = FILE A) ====================
  function flattenTreeFiles(node, acc = []) {
    if (!node) return acc;
    if (!node.isDir && node.path) acc.push(node.path);
    for (const ch of node.children || []) flattenTreeFiles(ch, acc);
    return acc;
  }

  function saveSecondaryTabScroll() {
    const rTab = getRightActiveTab();
    if (rTab && secTextarea && !$("secondaryCodePane")?.classList.contains("hidden")) {
      rTab.scrollTop = secTextarea.scrollTop;
      rTab.scrollLeft = secTextarea.scrollLeft;
      rTab.selectionStart = secTextarea.selectionStart;
    }
  }

  function syncSecondaryEditorScroll() {
    if (!secTextarea || !secHighlightContent || !secGutterContent) return;
    const maxTop = Math.max(0, secTextarea.scrollHeight - secTextarea.clientHeight);
    if (secTextarea.scrollTop > maxTop) secTextarea.scrollTop = maxTop;
    const st = secTextarea.scrollTop;
    const sl = secTextarea.scrollLeft;
    const tx = `translate3d(${-sl}px, ${-st}px, 0)`;
    secHighlightContent.style.transform = tx;
    if (secFindOverlay) secFindOverlay.style.transform = tx;
    secGutterContent.style.transform = `translate3d(0, ${-st}px, 0)`;
    const rTab = getRightActiveTab();
    if (rTab) {
      rTab.scrollTop = st;
      rTab.scrollLeft = sl;
    }
    if (
      state.syncSplitScroll &&
      state.splitOpen &&
      state.secondaryMode === "file" &&
      !syncScrollLock &&
      hasActiveCodeEditor()
    ) {
      syncScrollLock = true;
      const ratio = maxTop > 0 ? st / maxTop : 0;
      const priMaxTop = Math.max(0, textarea.scrollHeight - textarea.clientHeight);
      textarea.scrollTop = Math.round(ratio * priMaxTop);
      textarea.scrollLeft = sl;
      syncEditorScroll();
      syncScrollLock = false;
    }
    if (!secScrollRafPending) {
      secScrollRafPending = true;
      requestAnimationFrame(() => {
        secScrollRafPending = false;
        drawSecondaryMinimapViewport();
      });
    }
  }

  function getSecondaryCursorLineCol() {
    const val = secTextarea ? secTextarea.value : "";
    const pos = secTextarea ? (secTextarea.selectionStart || 0) : 0;
    const lines = val.slice(0, pos).split("\n");
    return {
      line: lines.length,
      col: lines[lines.length - 1].length + 1,
    };
  }

  function renderSecondaryCodeLayer() {
    if (!secTextarea || !secHighlightContent || !secGutterContent) return;
    const target = state.secondaryPath;
    if (!target || state.secondaryMode !== "file") return;

    const src = secTextarea.value;
    const lines = src.split("\n");
    const ext = currentFileExt(target).toLowerCase();
    const { line: curLine, col: curCol } = getSecondaryCursorLineCol();

    const fileDiags = new Map();
    for (const d of getAllDiagnostics()) {
      if (d.file === target) {
        const ln = d.span?.start?.line || 1;
        if (!fileDiags.has(ln) || d.severity === "error") {
          fileDiags.set(ln, d);
        }
      }
    }
    const bpSet = state.breakpoints[target] || new Set();

    const lineClasses = new Array(lines.length);
    const rightFocused = state.focusedEditorGroup === "right";
    for (let i = 0; i < lines.length; i++) {
      const ln = i + 1;
      const diag = fileDiags.get(ln);
      let cls = "code-line";
      if (ln === curLine && rightFocused) cls += " cur-line";
      if (diag) cls += diag.severity === "error" ? " diag-err" : " diag-warn";
      lineClasses[i] = cls;
    }

    const fileChanged = secondaryLayerCache.path !== target;
    const wrapOn = Boolean(state.settings.wordWrap);
    patchCodeLayerIncremental(secHighlightContent, secondaryLayerCache, target, ext, wrapOn, lines, lineClasses);
    patchGutterLayerIncremental(secGutterContent, secondaryLayerCache, lines.length, curLine, -1, bpSet, fileDiags, rightFocused);

    if (wrapOn) {
      const hKids = secHighlightContent.children;
      const gKids = secGutterContent.children;
      const count = Math.min(hKids.length, gKids.length);
      for (let i = 0; i < count; i++) {
        const rowPx = hKids[i].offsetHeight;
        if (rowPx > 0) gKids[i].style.height = rowPx + "px";
      }
    }

    const bc = $("secondaryBreadcrumbs");
    if (bc && fileChanged) {
      const parts = [state.config.name, ...target.split("/")];
      bc.innerHTML = parts.map((p) => `<span>${escapeHTML(p)}</span>`).join('<span style="opacity:0.45">›</span>');
    }
    const curInfo = $("secondaryCursorInfo");
    if (curInfo) {
      curInfo.textContent = `Ln ${curLine}, Col ${curCol}`;
    }
    cachedSecMinimap = { lines, fileDiags, bpSet };
    scheduleSecondaryMinimapRepaint(fileChanged);
    if (findState.open && findState.group === "right") {
      renderFindMatchOverlay();
    }
    syncSecondaryEditorScroll();
  }

  bindVSCodeMinimapSlider(
    secMinimap,
    () => secTextarea,
    () => cachedSecMinimap,
    secondaryMinimapUI,
    syncSecondaryEditorScroll,
    drawSecondaryMinimapViewport
  );

  function refreshSecondaryFileSelect() {
    const sel = $("secondaryFileSelect");
    if (!sel) return;
    const files = flattenTreeFiles(state.tree);
    sel.innerHTML = "";
    if (state.secondaryMode === "diff") {
      const opt = document.createElement("option");
      opt.value = "__diff__";
      opt.textContent = state.secondaryDiffTitle;
      sel.appendChild(opt);
    } else if (state.secondaryMode === "json_tree") {
      const opt = document.createElement("option");
      opt.value = "__json_tree__";
      opt.textContent = `🌳 JSON 構造ツリー: ${state.activePath}`;
      sel.appendChild(opt);
    } else if (state.secondaryMode === "lang_map") {
      const opt = document.createElement("option");
      opt.value = "__lang_map__";
      opt.textContent = `🧭 構造 & Lint マップ: ${state.activePath}`;
      sel.appendChild(opt);
    }
    for (const f of files) {
      const opt = document.createElement("option");
      opt.value = f;
      opt.textContent = f;
      if (state.secondaryMode === "file" && f === state.secondaryPath) opt.selected = true;
      sel.appendChild(opt);
    }
  }

  async function ensureRightTabLoaded(path) {
    let rTab = state.rightTabs.find((t) => t.path === path);
    const leftTab = state.tabs.find((t) => t.path === path);
    if (!rTab) {
      if (leftTab) {
        rTab = {
          kind: "file",
          path: leftTab.path,
          pinned: false,
          fileKind: leftTab.fileKind || "text",
          fileMeta: leftTab.fileMeta ? { ...leftTab.fileMeta } : {},
          content: leftTab.content || "",
          savedContent: leftTab.savedContent || "",
          scrollTop: 0,
          scrollLeft: 0,
          selectionStart: 0,
          csvSep: leftTab.csvSep || ",",
          rawBust: Date.now(),
        };
      } else {
        const res = await api(`/api/files/read?path=${encodeURIComponent(path)}`);
        const contentStr = typeof res.content === "string" ? res.content : "";
        rTab = {
          kind: "file",
          path: res.path,
          pinned: false,
          fileKind: res.kind || "text",
          fileMeta: {
            size: res.size || 0,
            ext: res.ext || "",
            mimeType: res.mimeType || "",
            truncated: Boolean(res.truncated),
            sha256: res.sha256 || "",
            pdfPages: res.pdfPages || 0,
            pe: res.pe || null,
          },
          content: contentStr,
          savedContent: contentStr,
          scrollTop: 0,
          scrollLeft: 0,
          selectionStart: 0,
          csvSep: detectCSVSeparator(res.path, contentStr),
          rawBust: Date.now(),
        };
      }
      state.rightTabs.push(rTab);
    } else if (leftTab) {
      // Keep buffer content strictly synced with Left tab if open on both sides
      rTab.content = leftTab.content;
      rTab.savedContent = leftTab.savedContent;
    }
    return rTab;
  }

  // ==================== VS CODE EDITOR LAYOUT, ORIENTATION & MAXIMIZE ENGINE ====================
  function applyEditorsSplitLayout() {
    const splitBox = $("editorsSplit");
    const leftGroup = $("leftEditorGroup");
    const secondaryPane = $("secondaryEditorPane");
    const splitResizer = $("splitEditorResizer");
    if (!splitBox || !leftGroup || !secondaryPane) return;

    const isVert = state.splitOrientation === "vertical";
    splitBox.classList.toggle("split-vertical", isVert);
    splitBox.classList.toggle("group-max-left", state.splitOpen && state.maximizedGroup === "left");
    splitBox.classList.toggle("group-max-right", state.splitOpen && state.maximizedGroup === "right");

    if (!state.splitOpen) {
      state.maximizedGroup = "";
      splitBox.classList.remove("group-max-left", "group-max-right");
      leftGroup.style.flex = "1 1 auto";
      secondaryPane.style.flex = "1 1 auto";
      return;
    }

    const ratio = Math.max(0.15, Math.min(0.85, state.splitRatio || 0.5));
    leftGroup.style.flex = `0 0 ${Math.round(ratio * 1000) / 10}%`;
    secondaryPane.style.flex = "1 1 0";
    if (splitResizer) {
      splitResizer.title = isVert
        ? "ドラッグして上下エディターの高さを調整 (ダブルクリックで 50:50 にリセット)"
        : "ドラッグして左右エディターの幅を調整 (ダブルクリックで 50:50 にリセット)";
    }
  }

  function setSplitOrientation(orient) {
    const next = orient === "vertical" ? "vertical" : "horizontal";
    state.splitOrientation = next;
    localStorage.setItem("gleam_ide_split_orient", next);
    applyEditorsSplitLayout();
    renderTabs();
    if (state.splitOpen) {
      renderSecondaryTabs();
      requestAnimationFrame(() => {
        syncEditorScroll();
        syncSecondaryEditorScroll();
      });
    }
    toast(next === "vertical" ? "⊟ エディターを上下2画面レイアウトに切り替えました" : "◫ エディターを左右2画面レイアウトに切り替えました");
  }

  function toggleSplitOrientation() {
    if (!state.splitOpen) {
      splitEditorInDirection("down");
      return;
    }
    setSplitOrientation(state.splitOrientation === "vertical" ? "horizontal" : "vertical");
  }

  function resetSplitRatio() {
    state.splitRatio = 0.5;
    state.maximizedGroup = "";
    localStorage.setItem("gleam_ide_split_ratio", "0.5");
    applyEditorsSplitLayout();
    renderTabs();
    toast("エディター分割比率を 50:50 にリセットしました");
  }

  function toggleSyncSplitScroll() {
    state.syncSplitScroll = !state.syncSplitScroll;
    renderTabs();
    if (state.syncSplitScroll) {
      syncEditorScroll();
      toast("🔗 2画面間の同期スクロールを有効にしました");
    } else {
      toast("2画面間の同期スクロールを解除しました");
    }
  }

  function toggleMaximizeEditorArea(targetGroup = null) {
    const grp = targetGroup || state.focusedEditorGroup || "left";
    if (state.splitOpen) {
      if (state.maximizedGroup === grp) {
        state.maximizedGroup = "";
        toast("2画面分割の表示比率を復元しました");
      } else {
        state.maximizedGroup = grp;
        setFocusedEditorGroup(grp);
        toast(grp === "right" ? "サブ エディターグループを最大化しました (Ctrl+K Ctrl+M で復元)" : "プライマリ エディターグループを最大化しました (Ctrl+K Ctrl+M で復元)");
      }
      renderTabs();
      return;
    }

    // Single-editor mode: toggle maximizing the entire center editor workspace (collapsing surrounding panels temporarily)
    const left = $("leftSidebar");
    const right = $("inspectorPane");
    const bottom = $("bottomPanel");
    if (!state.editorAreaMaximized) {
      state.prevMaxEditorState = {
        leftCollapsed: left.classList.contains("collapsed"),
        rightHidden: right.classList.contains("hidden"),
        bottomHidden: bottom.classList.contains("hidden"),
      };
      left.classList.add("collapsed");
      document.querySelectorAll(".act-btn").forEach((b) => b.classList.remove("active"));
      right.classList.add("hidden");
      bottom.classList.add("hidden");
      state.editorAreaMaximized = true;
      toast("エディター表示領域を最大化しました (⤡ または Ctrl+K Ctrl+M で元のパネル配置に復元)");
    } else {
      const p = state.prevMaxEditorState || {};
      if (!p.leftCollapsed) {
        left.classList.remove("collapsed");
        const activePanel = document.querySelector(".side-panel.active")?.id?.replace(/^panel-/, "") || "explorer";
        document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === activePanel));
      }
      if (!p.rightHidden) right.classList.remove("hidden");
      if (!p.bottomHidden) bottom.classList.remove("hidden");
      state.editorAreaMaximized = false;
    }
    syncLayoutButtonsUI();
    renderTabs();
  }

  async function splitEditorInDirection(direction = "right", explicitPath = "") {
    const isVert = direction === "down" || direction === "up";
    const nextOrient = isVert ? "vertical" : "horizontal";
    state.splitOrientation = nextOrient;
    state.maximizedGroup = "";
    localStorage.setItem("gleam_ide_split_orient", nextOrient);

    // Pick target file for the split pane
    let pick = explicitPath;
    if (!pick || pick.startsWith("pkg:") || pick.startsWith("git:")) {
      const otherOpenFileTab = [...state.tabs]
        .reverse()
        .find((t) => t.kind !== "package" && t.kind !== "git" && t.path !== state.activePath);
      const files = flattenTreeFiles(state.tree);
      pick = otherOpenFileTab?.path
        || files.find((f) => f !== state.activePath)
        || getActiveOrLastFilePath();
    }
    if (!pick) return;

    if (direction === "left" || direction === "up") {
      // Dock requested file into Primary (Left / Top) and keep previous primary file in Secondary (Right / Bottom)!
      const prevPrimary = getActiveOrLastFilePath();
      const secondFile = prevPrimary && prevPrimary !== pick ? prevPrimary : (state.secondaryPath || pick);
      await openFile(pick);
      await openInSecondarySplit(secondFile);
      setFocusedEditorGroup("left");
    } else {
      await openInSecondarySplit(pick);
      setFocusedEditorGroup("right");
    }
    applyEditorsSplitLayout();
  }

  function openCustomizeLayoutMenu(anchorEl) {
    const rect = anchorEl ? anchorEl.getBoundingClientRect() : { left: window.innerWidth - 280, bottom: 34 };
    const leftOpen = !$("leftSidebar")?.classList.contains("collapsed");
    const bottomOpen = !$("bottomPanel")?.classList.contains("hidden");
    const rightOpen = !$("inspectorPane")?.classList.contains("hidden");
    const isVert = state.splitOrientation === "vertical";

    showVSCodeContextMenu(rect.left, rect.bottom + 4, [
      {
        label: `${leftOpen ? "✓ " : "   "}プライマリ サイド バー`,
        kb: "Ctrl+B",
        run: () => toggleLeftSidebar(),
      },
      {
        label: `${bottomOpen ? "✓ " : "   "}ボトム パネル (出力 / ターミナル)`,
        kb: "Ctrl+J",
        run: () => toggleBottomPanel(),
      },
      {
        label: `${rightOpen ? "✓ " : "   "}ターゲット出力インスペクタ`,
        kb: "Ctrl+Alt+B",
        run: () => toggleRightInspector(),
      },
      {
        label: `${state.showActionToolbar ? "✓ " : "   "}アクション ツールバー`,
        run: () => toggleActionToolbar(),
      },
      {
        label: `${state.showStatusBar ? "✓ " : "   "}ステータス バー`,
        run: () => toggleStatusBar(),
      },
      { sep: true },
      {
        label: `${!state.splitOpen ? "● " : "   "}単一エディター (1画面)`,
        run: () => {
          state.splitOpen = false;
          state.maximizedGroup = "";
          setFocusedEditorGroup("left");
          renderTabs();
          renderSecondarySplit();
        },
      },
      {
        label: `${state.splitOpen && !isVert ? "● " : "   "}◫ 左右 2画面分割 (Split Right)`,
        kb: "Ctrl+\\",
        run: () => splitEditorInDirection("right"),
      },
      {
        label: `${state.splitOpen && isVert ? "● " : "   "}⊟ 上下 2画面分割 (Split Down)`,
        run: () => splitEditorInDirection("down"),
      },
      {
        label: "分割方向の切り替え (左右 ⇄ 上下)",
        kb: "Alt+Shift+0",
        disabled: !state.splitOpen,
        run: () => toggleSplitOrientation(),
      },
      {
        label: `${state.syncSplitScroll ? "✓ " : "   "}🔗 2画面の同期スクロール`,
        disabled: !state.splitOpen,
        run: () => toggleSyncSplitScroll(),
      },
      {
        label: "すべてのパネル幅・分割比率を標準にリセット",
        run: () => resetAllWorkbenchSizes(),
      },
      { sep: true },
      {
        label: "エディター領域を最大化 / 復元",
        kb: "Ctrl+K Ctrl+M",
        run: () => toggleMaximizeEditorArea(),
      },
      {
        label: `${state.zenMode ? "✓ " : "   "}Zen Mode (集中モード)`,
        kb: "Ctrl+K Z",
        run: () => toggleZenMode(),
      },
    ]);
  }

  function resetAllWorkbenchSizes() {
    const left = $("leftSidebar");
    const right = $("inspectorPane");
    const bottom = $("bottomPanel");
    if (left) {
      left.classList.remove("collapsed");
      left.style.width = "272px";
      localStorage.setItem("gleam_ide_left_w", "272");
      const activePanel = document.querySelector(".side-panel.active")?.id?.replace(/^panel-/, "") || "explorer";
      document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === activePanel));
    }
    if (right) {
      right.style.width = "345px";
      localStorage.setItem("gleam_ide_right_w", "345");
    }
    if (bottom) {
      bottom.classList.remove("maximized");
      bottom.style.height = "235px";
      localStorage.setItem("gleam_ide_bottom_h", "235");
    }
    state.splitRatio = 0.5;
    state.maximizedGroup = "";
    state.editorAreaMaximized = false;
    localStorage.setItem("gleam_ide_split_ratio", "0.5");
    syncLayoutButtonsUI();
    renderTabs();
    toast("すべての表示領域サイズを標準レイアウトにリセットしました");
  }

  async function openInSecondarySplit(path) {
    if (!path || path.startsWith("pkg:") || path.startsWith("git:")) return;
    saveSecondaryTabScroll();
    state.splitOpen = true;
    state.maximizedGroup = "";
    state.secondaryMode = "file";
    const rTab = await ensureRightTabLoaded(path);
    state.secondaryPath = path;
    if (isJSErlangFilePath(path)) {
      runLangAnalyzeNow(path, rTab.content);
    }
    renderTabs();
    await renderSecondarySplit();
  }

  async function toggleSplitEditorView() {
    if (state.splitOpen) {
      state.splitOpen = false;
      state.maximizedGroup = "";
      setFocusedEditorGroup("left");
      renderTabs();
      await renderSecondarySplit();
      return;
    }
    state.splitOpen = true;
    state.maximizedGroup = "";
    state.secondaryMode = "file";
    if (state.rightTabs.length === 0) {
      // Smart default: if File A and File B are open on the Left (say File B is active), put File A on the Right automatically!
      const otherOpenFileTab = [...state.tabs]
        .reverse()
        .find((t) => t.kind !== "package" && t.kind !== "git" && t.path !== state.activePath);
      const files = flattenTreeFiles(state.tree);
      const pick = otherOpenFileTab?.path
        || files.find((f) => f !== state.activePath)
        || getActiveOrLastFilePath();
      if (pick) {
        await ensureRightTabLoaded(pick);
        state.secondaryPath = pick;
      }
    } else if (!state.secondaryPath && state.rightTabs[0]) {
      state.secondaryPath = state.rightTabs[0].path;
    }
    renderTabs();
    await renderSecondarySplit();
  }

  async function renderSecondarySplit() {
    const pane = $("secondaryEditorPane");
    const splitResizer = $("splitEditorResizer");
    const leftGroup = $("leftEditorGroup");
    const codePane = $("secondaryCodePane");
    const specialPane = $("secondarySpecialView");
    if (!pane || !splitResizer) return;

    pane.classList.toggle("hidden", !state.splitOpen);
    splitResizer.classList.toggle("hidden", !state.splitOpen);
    renderTabs();

    if (!state.splitOpen) {
      if (findState.open && findState.group === "right") {
        findState.group = "left";
        dockFindWidgetToGroup("left");
        recomputeFindMatches({ pickMode: "fromAnchor", reveal: false });
      }
      if (leftGroup) leftGroup.style.flex = "1";
      pane.style.flex = "1";
      return;
    }

    refreshSecondaryFileSelect();
    renderSecondaryTabs();

    if (state.secondaryMode === "diff") {
      codePane?.classList.add("hidden");
      specialPane?.classList.remove("hidden");
      $("secondaryBreadcrumbs").textContent = state.secondaryDiffTitle || "Git Diff";
      $("secondaryCursorInfo").textContent = "Diff View";
      const html = state.secondaryDiffText
        .split("\n")
        .map((line) => {
          if (line.startsWith("+++") || line.startsWith("---") || line.startsWith("@@")) {
            return `<span class="diff-hdr">${escapeHTML(line)}</span>`;
          }
          if (line.startsWith("+")) return `<span class="diff-add">${escapeHTML(line)}</span>`;
          if (line.startsWith("-")) return `<span class="diff-del">${escapeHTML(line)}</span>`;
          return escapeHTML(line);
        })
        .join("\n");
      specialPane.innerHTML = `<pre class="secondary-code-view">${html}</pre>`;
      return;
    }

    if (state.secondaryMode === "json_tree") {
      const cur = getActiveTab();
      if (cur && cur.fileKind === "json") {
        codePane?.classList.add("hidden");
        specialPane?.classList.remove("hidden");
        $("secondaryBreadcrumbs").textContent = `JSON 構造ツリー — ${cur.path}`;
        $("secondaryCursorInfo").textContent = "JSON Tree";
        const st = cur.jsonStatus || validateJSONStrict(cur.content);
        if (st.valid) {
          specialPane.innerHTML = `<div class="secondary-code-view"><div class="json-tree-root">${buildJSONTreeHTML(st.value, "root", 0)}</div></div>`;
        } else {
          specialPane.innerHTML = `<div style="color:var(--err-red);white-space:normal;padding:12px">✕ JSON 記法エラーがあるためツリーを構築できません:<br/><strong>行 ${st.line}, 列 ${st.col}:</strong> ${escapeHTML(st.message)}</div>`;
        }
        return;
      }
      state.secondaryMode = "file";
    }

    if (state.secondaryMode === "lang_map") {
      const cur = getActiveTab();
      if (cur && isJSErlangFilePath(cur.path)) {
        codePane?.classList.add("hidden");
        specialPane?.classList.remove("hidden");
        const langTitle = isErlangFilePath(cur.path) ? "Erlang 構造 & Lint マップ" : "JavaScript 構造 & Lint マップ";
        $("secondaryBreadcrumbs").textContent = `${langTitle} — ${cur.path}`;
        $("secondaryCursorInfo").textContent = cur.langAnalysis?.engine || "Grammar & Lint";
        renderLangStructureMapPane(cur, specialPane);
        return;
      }
      state.secondaryMode = "file";
    }

    const files = flattenTreeFiles(state.tree);
    let target = state.secondaryPath;
    if (!target) {
      const otherTab = state.tabs.find((t) => t.kind !== "package" && t.kind !== "git" && t.path !== state.activePath);
      target = otherTab?.path || files.find((f) => f !== state.activePath) || getActiveOrLastFilePath();
    }
    if (!target) return;

    const rTab = await ensureRightTabLoaded(target);
    state.secondaryPath = rTab.path;
    renderSecondaryTabs();
    refreshSecondaryFileSelect();

    const fk = rTab.fileKind || "text";
    if (fk === "pdf") {
      codePane?.classList.add("hidden");
      specialPane?.classList.remove("hidden");
      $("secondaryBreadcrumbs").textContent = rTab.path;
      $("secondaryCursorInfo").textContent = `PDF (${formatBytes(rTab.fileMeta?.size || 0)})`;
      const rawURL = `/api/files/raw?path=${encodeURIComponent(rTab.path)}&t=${rTab.rawBust || Date.now()}`;
      specialPane.innerHTML = `<embed class="pdf-embed-frame" src="${rawURL}" type="application/pdf" style="width:100%;height:100%;border:none" />`;
      return;
    }
    if (fk === "image") {
      codePane?.classList.add("hidden");
      specialPane?.classList.remove("hidden");
      $("secondaryBreadcrumbs").textContent = rTab.path;
      $("secondaryCursorInfo").textContent = formatBytes(rTab.fileMeta?.size || 0);
      const rawURL = `/api/files/raw?path=${encodeURIComponent(rTab.path)}&t=${rTab.rawBust || Date.now()}`;
      specialPane.innerHTML = `<div class="sfv-image-stage"><img src="${rawURL}" alt="${escapeHTML(rTab.path)}" style="max-width:95%;max-height:90%;object-fit:contain" /></div>`;
      return;
    }
    if (fk === "binary") {
      codePane?.classList.add("hidden");
      specialPane?.classList.remove("hidden");
      $("secondaryBreadcrumbs").textContent = rTab.path;
      $("secondaryCursorInfo").textContent = `Binary (${formatBytes(rTab.fileMeta?.size || 0)})`;
      const peLine = rTab.fileMeta?.pe?.isPe
        ? `\nPE Header : ${rTab.fileMeta.pe.architecture} | ${rTab.fileMeta.pe.subsystem}\nEntryPoint: ${rTab.fileMeta.pe.entryPoint || "—"}`
        : "";
      specialPane.innerHTML = `<pre class="secondary-code-view" style="white-space:pre-wrap;color:var(--text-muted)">[BINARY SAFE PREVIEW]\nFile : ${escapeHTML(rTab.path)}\nSize : ${formatBytes(rTab.fileMeta?.size || 0)} (${rTab.fileMeta?.size || 0} bytes)${escapeHTML(peLine)}\n\n※ バイト単位の Hex 編集を行う場合は左側エディターで開いてください。</pre>`;
      return;
    }

    // Interactive Editable Code Surface on the Right Side!
    specialPane?.classList.add("hidden");
    codePane?.classList.remove("hidden");
    if (secTextarea) {
      if (secTextarea.value !== rTab.content) {
        secTextarea.value = rTab.content || "";
      }
      renderSecondaryCodeLayer();
      secTextarea.scrollTop = rTab.scrollTop || 0;
      secTextarea.scrollLeft = rTab.scrollLeft || 0;
      syncSecondaryEditorScroll();
      requestAnimationFrame(syncSecondaryEditorScroll);
    }
  }

  $("secondaryFileSelect").addEventListener("change", (e) => {
    if (e.target.value !== "__diff__" && e.target.value !== "__json_tree__" && e.target.value !== "__lang_map__") {
      openInSecondarySplit(e.target.value);
    }
  });

  if (secTextarea) {
    let secPointerDownScroll = null;
    secTextarea.addEventListener("pointerdown", () => {
      if (findState.open && findState.group === "right") {
        findState.pendingEditorSelection = null;
      }
      secPointerDownScroll = { top: secTextarea.scrollTop, left: secTextarea.scrollLeft };
      setTimeout(() => { secPointerDownScroll = null; }, 0);
    });
    secTextarea.addEventListener("focus", () => {
      setFocusedEditorGroup("right");
      if (secPointerDownScroll) {
        const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
        if (Math.abs(secTextarea.scrollTop - secPointerDownScroll.top) > lineH * 2) {
          secTextarea.scrollTop = secPointerDownScroll.top;
          secTextarea.scrollLeft = secPointerDownScroll.left;
          syncSecondaryEditorScroll();
        }
      } else if (findState.open && findState.group === "right" && findState.pendingEditorSelection) {
        const sel = findState.pendingEditorSelection;
        findState.pendingEditorSelection = null;
        const savedTop = secTextarea.scrollTop;
        const savedLeft = secTextarea.scrollLeft;
        const maxLen = secTextarea.value.length;
        secTextarea.setSelectionRange(Math.min(maxLen, sel.start), Math.min(maxLen, sel.end));
        secTextarea.scrollTop = savedTop;
        secTextarea.scrollLeft = savedLeft;
        syncSecondaryEditorScroll();
      }
      renderSecondaryCodeLayer();
    });
    secTextarea.addEventListener("scroll", syncSecondaryEditorScroll);
    secTextarea.addEventListener("click", () => {
      setFocusedEditorGroup("right");
      if (findState.open && findState.group === "right") {
        findState.pendingEditorSelection = null;
        findState.anchorOffset = secTextarea.selectionStart || 0;
      }
      renderSecondaryCodeLayer();
    });
    secTextarea.addEventListener("keyup", (e) => {
      if (e.isComposing || secEditorComposing || e.keyCode === 229) return;
      if (["ArrowUp", "ArrowDown", "ArrowLeft", "ArrowRight", "Home", "End"].includes(e.key)) {
        renderSecondaryCodeLayer();
      }
    });
    secTextarea.addEventListener("compositionstart", () => {
      secEditorComposing = true;
    });
    secTextarea.addEventListener("compositionend", () => {
      secEditorComposing = false;
      secTextarea.dispatchEvent(new Event("input"));
    });
    secTextarea.addEventListener("input", (e) => {
      if (findState.open && findState.group === "right") {
        findState.pendingEditorSelection = null;
      }
      const rTab = getRightActiveTab();
      if (!rTab) return;
      if (e.isComposing || secEditorComposing) {
        rTab.content = secTextarea.value;
        renderSecondaryCodeLayer();
        return;
      }
      const wasDirty = Boolean(rTab._uiDirty);
      rTab.content = secTextarea.value;
      syncBufferAcrossGroups(rTab.path, secTextarea.value, false);
      if (state.activePath === rTab.path && isTabUsingCodeEditor(getActiveTab()) && document.activeElement !== textarea) {
        textarea.value = secTextarea.value;
        renderEditorLayer();
      }
      const nowDirty = isTabDirty(rTab);
      rTab._uiDirty = nowDirty;
      if (wasDirty !== nowDirty) {
        renderTabs();
        renderSecondaryTabs();
      }
      renderSecondaryCodeLayer();
      if (findState.open && (findState.group === "right" || state.activePath === rTab.path)) {
        recomputeFindMatches({ pickMode: "keepNearest", reveal: false });
      }
      if (rTab.path.endsWith(".gleam") || rTab.path === "gleam.toml") {
        triggerLiveAnalyze();
      } else if (isJSErlangFilePath(rTab.path)) {
        scheduleLangAnalyze(rTab.path, secTextarea.value);
      }
      if (state.settings.autoSave) {
        clearTimeout(autoSaveTimer);
        autoSaveTimer = setTimeout(() => saveSpecificTab(rTab, { isAutoSave: true }), 1100);
      }
    });
    secTextarea.addEventListener("keydown", (e) => {
      if (e.isComposing || secEditorComposing || e.keyCode === 229) return;
      // VS Code Viewport Line Scroll without moving caret
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
        e.preventDefault();
        const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
        secTextarea.scrollTop += e.key === "ArrowUp" ? -lineH : lineH;
        syncSecondaryEditorScroll();
        return;
      }
      // Ctrl+/ -> toggle language-aware line comment in secondary editor
      if ((e.ctrlKey || e.metaKey) && e.key === "/") {
        e.preventDefault();
        const rTab = getRightActiveTab();
        const prefix = commentPrefixForPath(rTab?.path || "");
        const escapedPrefix = prefix.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
        const stripRe = new RegExp(`^(\\s*)${escapedPrefix}\\s?`);
        const val = secTextarea.value;
        const start = secTextarea.selectionStart;
        const end = secTextarea.selectionEnd;
        const lineStart = val.lastIndexOf("\n", start - 1) + 1;
        let lineEnd = val.indexOf("\n", end);
        if (lineEnd < 0) lineEnd = val.length;
        const lines = val.slice(lineStart, lineEnd).split("\n");
        const allCommented = lines.every((l) => l.trim().startsWith(prefix));
        const next = lines
          .map((l) => (allCommented ? l.replace(stripRe, "$1") : l.replace(/^(\s*)/, `$1${prefix} `)))
          .join("\n");
        secTextarea.value = val.slice(0, lineStart) + next + val.slice(lineEnd);
        secTextarea.setSelectionRange(lineStart, lineStart + next.length);
        secTextarea.dispatchEvent(new Event("input"));
        return;
      }
      if (e.key === "Tab") {
        e.preventDefault();
        const s = secTextarea.selectionStart;
        const end = secTextarea.selectionEnd;
        const val = secTextarea.value;
        if (s === end && !e.shiftKey) {
          secTextarea.value = val.slice(0, s) + "  " + val.slice(end);
          secTextarea.setSelectionRange(s + 2, s + 2);
        } else {
          const lineStart = val.lastIndexOf("\n", s - 1) + 1;
          const edited = val.slice(lineStart, end)
            .split("\n")
            .map((l) => (e.shiftKey ? l.replace(/^  /, "") : "  " + l))
            .join("\n");
          secTextarea.value = val.slice(0, lineStart) + edited + val.slice(end);
          secTextarea.setSelectionRange(lineStart, lineStart + edited.length);
        }
        secTextarea.dispatchEvent(new Event("input"));
        return;
      }
      if (e.key === "Enter") {
        e.preventDefault();
        const pos = secTextarea.selectionStart;
        const val = secTextarea.value;
        const lineStart = val.lastIndexOf("\n", pos - 1) + 1;
        const curLineText = val.slice(lineStart, pos);
        const indentMatch = curLineText.match(/^\s*/);
        let indent = indentMatch ? indentMatch[0] : "";
        const trimmed = curLineText.trimEnd();
        const nextChar = val[pos];
        if (trimmed.endsWith("{") || trimmed.endsWith("(") || trimmed.endsWith("[") || trimmed.endsWith("->")) {
          if ((nextChar === "}" || nextChar === ")" || nextChar === "]") && !trimmed.endsWith("->")) {
            const insert = "\n" + indent + "  \n" + indent;
            secTextarea.value = val.slice(0, pos) + insert + val.slice(pos);
            const caret = pos + 1 + indent.length + 2;
            secTextarea.setSelectionRange(caret, caret);
            secTextarea.dispatchEvent(new Event("input"));
            return;
          }
          indent += "  ";
        }
        const insert = "\n" + indent;
        secTextarea.value = val.slice(0, pos) + insert + val.slice(pos);
        secTextarea.setSelectionRange(pos + insert.length, pos + insert.length);
        secTextarea.dispatchEvent(new Event("input"));
        return;
      }
      const pairs = { "{": "}", "(": ")", "[": "]", '"': '"' };
      if (pairs[e.key] && !e.ctrlKey && !e.metaKey && !e.altKey) {
        const start = secTextarea.selectionStart;
        const end = secTextarea.selectionEnd;
        const val = secTextarea.value;
        if (e.key === '"' && val[start] === '"') {
          e.preventDefault();
          secTextarea.setSelectionRange(start + 1, start + 1);
          return;
        }
        if (start !== end) {
          e.preventDefault();
          const sel = val.slice(start, end);
          secTextarea.value = val.slice(0, start) + e.key + sel + pairs[e.key] + val.slice(end);
          secTextarea.setSelectionRange(start + 1, end + 1);
          secTextarea.dispatchEvent(new Event("input"));
        } else if (!/[a-zA-Z0-9_"]/.test(val[start] || "")) {
          e.preventDefault();
          secTextarea.value = val.slice(0, start) + e.key + pairs[e.key] + val.slice(end);
          secTextarea.setSelectionRange(start + 1, start + 1);
          secTextarea.dispatchEvent(new Event("input"));
        }
      }
    });
    secTextarea.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      setFocusedEditorGroup("right");
      const rTab = getRightActiveTab();
      const canRunRight = Boolean(rTab && isRunnableFilePath(rTab.path));
      const isGleamRight = Boolean(rTab && rTab.path.toLowerCase().endsWith(".gleam"));
      showVSCodeContextMenu(e.clientX, e.clientY, [
        {
          label: "▶ このファイルを実行 (Run)",
          disabled: !canRunRight,
          run: () => rTab && runFile(rTab.path),
        },
        ...(isGleamRight
          ? [{ label: "🐞 このファイルをデバッグ実行", run: () => rTab && startDebugging(rTab.path) }]
          : []),
        { sep: true },
        {
          label: "左側のエディターと入れ替える (左 ⇄ 右)",
          run: () => swapLeftAndRightEditors(),
        },
        {
          label: "左側のエディターへ移動",
          disabled: !rTab,
          run: () => rTab && moveTabToOtherSide(rTab.path, "right"),
        },
        { sep: true },
        {
          label: "保存",
          kb: "Ctrl+S",
          disabled: !rTab || !isTabDirty(rTab),
          run: () => rTab && saveSpecificTab(rTab),
        },
        {
          label: "コピー",
          kb: "Ctrl+C",
          run: () => {
            const sel = secTextarea.value.slice(secTextarea.selectionStart, secTextarea.selectionEnd);
            if (sel) navigator.clipboard?.writeText(sel);
          },
        },
        {
          label: "貼り付け",
          kb: "Ctrl+V",
          run: async () => {
            try {
              const clip = await navigator.clipboard.readText();
              if (clip) {
                const s = secTextarea.selectionStart;
                const end = secTextarea.selectionEnd;
                secTextarea.value = secTextarea.value.slice(0, s) + clip + secTextarea.value.slice(end);
                secTextarea.setSelectionRange(s + clip.length, s + clip.length);
                secTextarea.dispatchEvent(new Event("input"));
              }
            } catch (_) {}
          },
        },
        { sep: true },
        {
          label: "パスのコピー",
          disabled: !rTab,
          run: () => rTab && copySpecificFilePath(rTab.path, false),
        },
        {
          label: "エクスプローラーで表示",
          disabled: !rTab,
          run: () => rTab && revealInExplorer(rTab.path),
        },
      ]);
    });
  }

  function forwardWheelToSecondaryEditor(e) {
    if (!secTextarea) return;
    e.preventDefault();
    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    let dy = e.deltaY;
    let dx = e.deltaX;
    if (e.deltaMode === 1) { dy *= lineH; dx *= lineH; }
    else if (e.deltaMode === 2) { dy *= secTextarea.clientHeight * 0.85; }
    if (e.shiftKey && dx === 0) {
      dx = dy;
      dy = 0;
    }
    secTextarea.scrollTop += dy;
    secTextarea.scrollLeft += dx;
    syncSecondaryEditorScroll();
  }

  if (secGutterEl && secTextarea) {
    secGutterEl.addEventListener("wheel", forwardWheelToSecondaryEditor, { passive: false });
  }
  if (secMinimap && secTextarea) {
    secMinimap.addEventListener("wheel", forwardWheelToSecondaryEditor, { passive: false });
  }

  const DROP_ZONE_CLASSES = ["zone-left", "zone-right", "zone-top", "zone-bottom", "zone-center", "half-left", "half-right"];

  function hideSplitDropOverlays() {
    for (const id of ["leftSplitDropOverlay", "rightSplitDropOverlay"]) {
      const ov = $(id);
      if (ov) {
        ov.classList.add("hidden");
        ov.classList.remove(...DROP_ZONE_CLASSES);
      }
    }
  }

  // Authentic VS Code 5-Zone Compass Drop Target Calculation (Left / Right / Top / Bottom / Center)
  function computeCompassDropZone(groupEl, clientX, clientY) {
    const rect = groupEl.getBoundingClientRect();
    const topBarH = 36;
    const bodyTop = rect.top + topBarH;
    const bodyH = Math.max(1, rect.height - topBarH);
    const rx = Math.max(0, Math.min(1, (clientX - rect.left) / Math.max(1, rect.width)));
    const ry = Math.max(0, Math.min(1, (clientY - bodyTop) / bodyH));

    // Distance to each edge; outer ~22% margin triggers directional split docking just like VS Code!
    const edgeMarginX = 0.22;
    const edgeMarginY = 0.23;
    const candidates = [];
    if (rx < edgeMarginX) candidates.push({ zone: "left", dist: rx / edgeMarginX });
    if (rx > 1 - edgeMarginX) candidates.push({ zone: "right", dist: (1 - rx) / edgeMarginX });
    if (ry < edgeMarginY) candidates.push({ zone: "top", dist: ry / edgeMarginY });
    if (ry > 1 - edgeMarginY) candidates.push({ zone: "bottom", dist: (1 - ry) / edgeMarginY });
    if (candidates.length === 0) return "center";
    candidates.sort((a, b) => a.dist - b.dist);
    return candidates[0].zone;
  }

  function updateCompassOverlayUI(overlayId, labelId, zone, groupSide, fileName) {
    const overlay = $(overlayId);
    const label = $(labelId);
    if (!overlay || !label) return;
    overlay.classList.remove("hidden", ...DROP_ZONE_CLASSES);
    overlay.classList.add(`zone-${zone}`);
    const labels = {
      left: `⬅ 左側に左右分割で配置: ${fileName}`,
      right: `➡ 右側に左右分割で配置: ${fileName}`,
      top: `⬆ 上側に上下分割で配置: ${fileName}`,
      bottom: `⬇ 下側に上下分割で配置: ${fileName}`,
      center: groupSide === "right"
        ? `⬚ このエディターグループで開く: ${fileName}`
        : `⬚ プライマリ エディターで開く: ${fileName}`,
    };
    label.textContent = labels[zone] || fileName;
  }

  async function executeCompassDrop(payload, hostGroup, zone) {
    const srcPath = payload?.path;
    if (!srcPath || srcPath.startsWith("pkg:") || srcPath.startsWith("git:")) return;

    if (zone === "center") {
      if (payload.source !== hostGroup) {
        await handleDropOnTabBar(payload, hostGroup, "", true);
      } else if (hostGroup === "right") {
        await openInSecondarySplit(srcPath);
      } else {
        await openFile(srcPath);
      }
      return;
    }

    if (zone === "right") {
      await splitEditorInDirection("right", srcPath);
      if (payload.source === "left" && state.tabs.length > 1) {
        await closeTab(srcPath, true);
      }
      return;
    }

    if (zone === "bottom") {
      await splitEditorInDirection("down", srcPath);
      if (payload.source === "left" && state.tabs.length > 1) {
        await closeTab(srcPath, true);
      }
      return;
    }

    if (zone === "left") {
      await splitEditorInDirection("left", srcPath);
      if (payload.source === "right" && state.rightTabs.length > 1 && state.secondaryPath !== srcPath) {
        await closeRightTab(srcPath, true);
      }
      return;
    }

    if (zone === "top") {
      await splitEditorInDirection("up", srcPath);
      if (payload.source === "right" && state.rightTabs.length > 1 && state.secondaryPath !== srcPath) {
        await closeRightTab(srcPath, true);
      }
    }
  }

  function bindTabBarWheelHorizontalScroll(barEl) {
    if (!barEl) return;
    barEl.addEventListener("wheel", (e) => {
      if (barEl.scrollWidth <= barEl.clientWidth) return;
      const delta = Math.abs(e.deltaX) > Math.abs(e.deltaY) ? e.deltaX : e.deltaY;
      if (delta === 0) return;
      e.preventDefault();
      let px = delta;
      if (e.deltaMode === 1) px *= 28;
      else if (e.deltaMode === 2) px *= 180;
      barEl.scrollLeft += px;
    }, { passive: false });
  }

  function initSplitEditorDragAndDrop() {
    const leftGroup = $("leftEditorGroup");
    const rightGroup = $("secondaryEditorPane");
    const leftBar = $("tabsBar");
    const rightBar = $("secondaryTabsBar");

    if (leftBar) {
      bindTabBarWheelHorizontalScroll(leftBar);
      leftBar.addEventListener("contextmenu", (e) => showTabBarEmptyContextMenu(e, "left"));
      leftBar.addEventListener("dragover", (e) => {
        if (!state.dragTabPayload) return;
        e.preventDefault();
      });
      leftBar.addEventListener("drop", async (e) => {
        if (e.target.closest(".tab-item") || !state.dragTabPayload) return;
        e.preventDefault();
        const payload = state.dragTabPayload;
        hideSplitDropOverlays();
        await handleDropOnTabBar(payload, "left", "", true);
      });
    }

    if (rightBar) {
      bindTabBarWheelHorizontalScroll(rightBar);
      rightBar.addEventListener("contextmenu", (e) => showTabBarEmptyContextMenu(e, "right"));
      rightBar.addEventListener("dragover", (e) => {
        if (!state.dragTabPayload) return;
        e.preventDefault();
      });
      rightBar.addEventListener("drop", async (e) => {
        if (e.target.closest(".tab-item") || !state.dragTabPayload) return;
        e.preventDefault();
        const payload = state.dragTabPayload;
        hideSplitDropOverlays();
        await handleDropOnTabBar(payload, "right", "", true);
      });
    }

    const wireCompassEditorGroup = (groupEl, groupName, overlayId, labelId, otherOverlayId) => {
      if (!groupEl) return;
      groupEl.addEventListener("mousedown", () => setFocusedEditorGroup(groupName));
      groupEl.addEventListener("dragover", (e) => {
        if (!state.dragTabPayload || e.target.closest(".tabs-header")) {
          $(overlayId)?.classList.add("hidden");
          return;
        }
        e.preventDefault();
        $(otherOverlayId)?.classList.add("hidden");
        const zone = computeCompassDropZone(groupEl, e.clientX, e.clientY);
        // Suppress no-op center overlay if dragging a tab onto the center of its own already-active pane
        if (
          zone === "center" &&
          state.dragTabPayload.source === groupName &&
          ((groupName === "left" && state.activePath === state.dragTabPayload.path) ||
           (groupName === "right" && state.secondaryPath === state.dragTabPayload.path))
        ) {
          $(overlayId)?.classList.add("hidden");
          return;
        }
        const leaf = state.dragTabPayload.path.split("/").pop();
        updateCompassOverlayUI(overlayId, labelId, zone, groupName, leaf);
      });
      groupEl.addEventListener("dragleave", (e) => {
        if (!e.relatedTarget || !groupEl.contains(e.relatedTarget)) {
          $(overlayId)?.classList.add("hidden");
        }
      });
      groupEl.addEventListener("drop", async (e) => {
        if (!state.dragTabPayload || e.target.closest(".tabs-header")) return;
        e.preventDefault();
        const payload = state.dragTabPayload;
        const zone = computeCompassDropZone(groupEl, e.clientX, e.clientY);
        hideSplitDropOverlays();
        await executeCompassDrop(payload, groupName, zone);
      });
    };

    wireCompassEditorGroup(leftGroup, "left", "leftSplitDropOverlay", "leftSplitDropLabel", "rightSplitDropOverlay");
    wireCompassEditorGroup(rightGroup, "right", "rightSplitDropOverlay", "rightSplitDropLabel", "leftSplitDropOverlay");
  }

  // ==================== MULTI-FORMAT SPECIALIZED VIEWERS & EDITORS ====================
  // 1) PDF Viewer, 2) Image Viewer, 3) PE & Binary Hex Editor, 4) Rainbow CSV Editor, 5) Strict JSON Validator
  const HEX_PAGE_SIZE = 4096;
  const CSV_ROWS_PER_PAGE = 200;

  function renderFileModeBar(tab) {
    const bar = $("fileModeBar");
    if (!tab || tab.kind === "package" || tab.forceHex) {
      bar.classList.add("hidden");
      return;
    }

    const fk = tab.fileKind || "text";

    // A. Strict JSON Syntax Validation Banner
    if (fk === "json") {
      const st = tab.jsonStatus || validateJSONStrict(tab.content);
      bar.classList.remove("hidden", "json-valid", "json-invalid", "warn-banner");
      bar.classList.add(st.valid ? "json-valid" : "json-invalid");

      if (st.valid) {
        const lineCount = tab.content.split("\n").length;
        bar.innerHTML = `
          <div class="fmb-left">
            <span class="json-badge-ok">✓ 有効な JSON (RFC 8259 準拠)</span>
            <span style="color:var(--text-muted)">ルート構造: <strong>${escapeHTML(st.summary)}</strong> · ${lineCount} 行</span>
          </div>
          <div class="fmb-right">
            <button class="fmb-btn" id="btnJsonPretty" title="2スペースインデントで綺麗に整形">✨ 整形 (Pretty Print)</button>
            <button class="fmb-btn" id="btnJsonMinify" title="空白を除去して1行に圧縮">🗜 1行圧縮 (Minify)</button>
            <button class="fmb-btn ${state.splitOpen && state.secondaryMode === "json_tree" ? "active" : ""}" id="btnJsonTree" title="分割ペインに折りたたみ可能な JSON 構造ツリーを表示">🌳 JSON ツリー表示</button>
            <button class="fmb-btn" id="btnJsonToHex" title="バイト単位の Hex エディタで表示">🔢 Hex 表示</button>
            <button class="fmb-btn primary" id="btnJsonSave">💾 保存</button>
          </div>
        `;
        $("btnJsonPretty").onclick = () => {
          try {
            const parsed = JSON.parse(tab.content);
            const pretty = JSON.stringify(parsed, null, 2) + "\n";
            applyActiveBufferUpdate(pretty, { markSaved: false });
            updateJSONValidationForTab(tab);
            toast("JSON を 2スペースで整形しました");
          } catch (err) {
            toast("JSON 整形失敗: " + err.message);
          }
        };
        $("btnJsonMinify").onclick = () => {
          try {
            const parsed = JSON.parse(tab.content);
            const mini = JSON.stringify(parsed);
            applyActiveBufferUpdate(mini, { markSaved: false });
            updateJSONValidationForTab(tab);
            toast("JSON を 1行に圧縮しました");
          } catch (err) {
            toast("JSON 圧縮失敗: " + err.message);
          }
        };
        $("btnJsonTree").onclick = () => {
          if (state.splitOpen && state.secondaryMode === "json_tree") {
            state.splitOpen = false;
            state.secondaryMode = "file";
          } else {
            state.splitOpen = true;
            state.secondaryMode = "json_tree";
          }
          renderFileModeBar(tab);
          renderSecondarySplit();
        };
        $("btnJsonToHex").onclick = () => openFile(tab.path, 0, 1, { forceHex: true });
        $("btnJsonSave").onclick = () => saveActiveFile();
      } else {
        bar.innerHTML = `
          <div class="fmb-left">
            <span class="json-badge-err">✕ JSON 記法エラー (無効な JSON)</span>
            <span style="color:var(--text-main)"><strong>行 ${st.line}, 列 ${st.col}:</strong> ${escapeHTML(st.message)}</span>
          </div>
          <div class="fmb-right">
            <button class="fmb-btn err-jump" id="btnJsonJumpErr">🎯 エラー箇所へ移動 (Ln ${st.line}, Col ${st.col})</button>
            <button class="fmb-btn" id="btnJsonOpenProblems">⚠ 問題パネルを開く</button>
          </div>
        `;
        $("btnJsonJumpErr").onclick = () => jumpToLineCol(st.line, st.col);
        $("btnJsonOpenProblems").onclick = () => activateBottomTab("problems");
      }
      return;
    }

    // B. Rainbow CSV Mode & Toolbar
    if (fk === "csv") {
      const sep = tab.csvSep || detectCSVSeparator(tab.path, tab.content);
      tab.csvSep = sep;
      const grid = parseCSVGrid(tab.content, sep);
      const colCount = grid.reduce((m, r) => Math.max(m, r.length), 0);
      const dataRows = Math.max(0, grid.length - 1);
      const isTable = tab.csvMode !== "raw";

      bar.classList.remove("hidden", "json-valid", "json-invalid", "warn-banner");
      bar.innerHTML = `
        <div class="fmb-left">
          <button class="fmb-btn ${isTable ? "active" : ""}" id="btnCsvTableMode">📊 カラフル列テーブル編集</button>
          <button class="fmb-btn ${!isTable ? "active" : ""}" id="btnCsvRawMode">🌈 Rainbow CSV テキスト編集</button>
          <span class="sfv-pill">${sep === "\t" ? "TSV (タブ区切り)" : "CSV (カンマ区切り)"} · ${dataRows} データ行 × ${colCount} 列</span>
        </div>
        <div class="fmb-right">
          ${isTable ? `<input type="text" id="csvFilterInput" class="ide-input small" style="width:165px" placeholder="🔍 行を絞り込み..." value="${escapeHTML(tab.csvFilter || "")}" />` : ""}
          ${isTable ? `<button class="fmb-btn" id="btnCsvAddRow">+ 行を追加</button>` : ""}
          ${isTable ? `<button class="fmb-btn" id="btnCsvAddCol">+ 列を追加</button>` : ""}
          <button class="fmb-btn" id="btnCsvHex">🔢 Hex 表示</button>
          <button class="fmb-btn primary" id="btnCsvSave">💾 保存 (Ctrl+S)</button>
        </div>
      `;

      $("btnCsvTableMode").onclick = () => switchCsvMode(tab, "table");
      $("btnCsvRawMode").onclick = () => switchCsvMode(tab, "raw");
      $("btnCsvHex").onclick = () => openFile(tab.path, 0, 1, { forceHex: true });
      $("btnCsvSave").onclick = () => saveActiveFile();

      if (isTable) {
        const filterInput = $("csvFilterInput");
        filterInput.oninput = (e) => {
          tab.csvFilter = e.target.value;
          tab.csvPage = 0;
          renderCsvTableSurface(tab);
        };
        $("btnCsvAddRow").onclick = () => {
          const rows = parseCSVGrid(tab.content, sep);
          const cols = Math.max(1, rows.reduce((m, r) => Math.max(m, r.length), 0));
          rows.push(new Array(cols).fill(""));
          tab.content = serializeCSVGrid(rows, sep);
          const totalPages = Math.max(1, Math.ceil(Math.max(0, rows.length - 1) / CSV_ROWS_PER_PAGE));
          tab.csvPage = totalPages - 1;
          renderTabs();
          renderFileModeBar(tab);
          renderCsvTableSurface(tab);
        };
        $("btnCsvAddCol").onclick = async () => {
          const rows = parseCSVGrid(tab.content, sep);
          const nextIdx = (rows[0]?.length || 0) + 1;
          const colName = await askInputModal({
            title: "CSV 新規列の追加",
            label: "追加する列のヘッダー名を入力してください:",
            defaultValue: `column_${nextIdx}`,
          });
          if (colName === null) return;
          if (rows.length === 0) {
            rows.push([colName || `column_${nextIdx}`]);
          } else {
            const maxCols = rows.reduce((m, r) => Math.max(m, r.length), 0);
            rows.forEach((r, rIdx) => {
              while (r.length < maxCols) r.push("");
              r.push(rIdx === 0 ? (colName || `column_${nextIdx}`) : "");
            });
          }
          tab.content = serializeCSVGrid(rows, sep);
          renderTabs();
          renderFileModeBar(tab);
          renderCsvTableSurface(tab);
        };
      }
      return;
    }

    // C. Large Text (> 1MB) Truncation Guard Banner
    if (fk === "large_text" || tab.fileMeta?.truncated) {
      bar.classList.remove("hidden", "json-valid", "json-invalid", "lang-js-banner", "lang-erl-banner");
      bar.classList.add("warn-banner");
      bar.innerHTML = `
        <div class="fmb-left">
          <span style="color:var(--warn-amber);font-weight:600">🛡 大容量ファイル保護モード (${formatBytes(tab.fileMeta?.size || 0)})</span>
          <span style="color:var(--text-muted)">フリーズ防止のため先頭 1 MB のみ表示しています。全域の参照・バイト編集は Hex エディタを使用してください。</span>
        </div>
        <div class="fmb-right">
          <button class="fmb-btn primary" id="btnLargeOpenHex">🔢 Hex エディタで開く</button>
        </div>
      `;
      $("btnLargeOpenHex").onclick = () => openFile(tab.path, 0, 1, { forceHex: true });
      return;
    }

    // D. JavaScript / TypeScript & Erlang / OTP Grammar, Lint & Structure Banner
    if (isJSErlangFilePath(tab.path)) {
      const isErl = isErlangFilePath(tab.path);
      const lower = tab.path.toLowerCase();
      const an = tab.langAnalysis;
      const diags = an?.diagnostics || state.clientDiagnostics[tab.path] || [];
      const errCount = diags.filter((d) => d.severity === "error").length;
      const warnCount = diags.length - errCount;

      bar.classList.remove("hidden", "json-valid", "json-invalid", "warn-banner", "lang-js-banner", "lang-erl-banner");
      if (errCount > 0) bar.classList.add("json-invalid");
      else if (warnCount > 0) bar.classList.add("warn-banner");
      else bar.classList.add(isErl ? "lang-erl-banner" : "lang-js-banner");

      const langLabel = isErl
        ? (lower.endsWith(".hrl") ? "⚡ Erlang Header (.hrl)" : lower.endsWith(".app") || lower.endsWith(".app.src") ? "⚡ OTP App Spec" : "⚡ Erlang / OTP")
        : (lower.endsWith(".d.ts") || lower.endsWith(".ts") || lower.endsWith(".tsx")
            ? "🔷 TypeScript"
            : lower.endsWith(".cjs")
            ? "🟨 JavaScript (CommonJS)"
            : "🟨 JavaScript (ESM)");

      let statusHTML = `<span class="sfv-pill">構文・Lint 解析中...</span>`;
      if (an) {
        if (errCount > 0) {
          statusHTML = `<span class="json-badge-err">✕ 構文エラー ${errCount} 件${warnCount > 0 ? ` · Lint ${warnCount} 件` : ""}</span>`;
        } else if (warnCount > 0) {
          statusHTML = `<span class="lang-badge-warn">⚠ 構文 OK · Lint 指摘 ${warnCount} 件</span>`;
        } else {
          statusHTML = `<span class="json-badge-ok">✓ 構文・Lint OK</span>`;
        }
      }

      const metaPills = [];
      if (an) {
        if (isErl && an.moduleName) {
          metaPills.push(`<span class="sfv-pill">-module(<strong>${escapeHTML(an.moduleName)}</strong>)</span>`);
        } else if (!isErl && an.moduleKind) {
          metaPills.push(`<span class="sfv-pill">${escapeHTML(an.moduleKind)}</span>`);
        }
        if ((an.behaviours || []).length > 0) {
          metaPills.push(`<span class="sfv-pill">OTP: <strong>${escapeHTML(an.behaviours.join(", "))}</strong></span>`);
        }
        metaPills.push(`<span class="sfv-pill">公開 Export: <strong>${an.exportsCount ?? 0}</strong></span>`);
        metaPills.push(`<span class="sfv-pill">シンボル: <strong>${(an.symbols || []).length}</strong></span>`);
        if ((an.ffiLinks || []).length > 0) {
          const brokenFFI = an.ffiLinks.some((f) => !f.foundInTarget);
          metaPills.push(
            `<span class="sfv-pill ${brokenFFI ? "dirty" : "safe"}">✦ Gleam FFI: ${(an.ffiLinks || []).length} 件</span>`
          );
        }
      }

      const mapActive = state.splitOpen && state.secondaryMode === "lang_map";
      const canRun = isRunnableFilePath(tab.path);
      const firstDiag = diags[0] || null;

      bar.innerHTML = `
        <div class="fmb-left">
          <span class="lang-badge-pill ${isErl ? "erl" : "js"}">${langLabel}</span>
          ${statusHTML}
          ${metaPills.join("")}
        </div>
        <div class="fmb-right">
          ${firstDiag ? `<button class="fmb-btn ${errCount > 0 ? "err-jump" : ""}" id="btnLangNextIssue" title="検出された構文エラー / Lint 指摘箇所へジャンプ">🎯 問題箇所へ移動 (Ln ${firstDiag.span?.start?.line || 1})</button>` : ""}
          <button class="fmb-btn ${mapActive ? "active" : ""}" id="btnToggleLangMap" title="関数一覧・公開 Export・Gleam FFI 連携・Lint クイックフィックス・色分け凡例を右ペインにわかりやすく一覧表示">🧭 構造 &amp; Lint マップ</button>
          <button class="fmb-btn" id="btnLangFormat" title="インデントと構文レイアウトを綺麗に整形 (Shift+Alt+F)">✨ 整形</button>
          ${canRun ? `<button class="fmb-btn" id="btnLangRun" title="このファイルを直接実行">▶ 実行</button>` : ""}
          <button class="fmb-btn primary" id="btnLangSave" title="保存 (Ctrl+S)">💾 保存</button>
        </div>
      `;

      if (firstDiag) {
        $("btnLangNextIssue").onclick = () => {
          const curLn = getCursorLineCol().line;
          const sorted = [...diags].sort((a, b) => (a.span?.start?.line || 1) - (b.span?.start?.line || 1));
          const next = sorted.find((d) => (d.span?.start?.line || 1) > curLn) || sorted[0];
          if (next) {
            jumpToLineCol(next.span?.start?.line || 1, next.span?.start?.column || 1);
          }
        };
      }
      $("btnToggleLangMap").onclick = () => {
        if (state.splitOpen && state.secondaryMode === "lang_map") {
          state.splitOpen = false;
          state.secondaryMode = "file";
        } else {
          state.splitOpen = true;
          state.maximizedGroup = "";
          state.secondaryMode = "lang_map";
          if (!tab.langAnalysis) {
            runLangAnalyzeNow(tab.path, tab.content);
          }
        }
        renderFileModeBar(tab);
        renderSecondarySplit();
      };
      $("btnLangFormat").onclick = () => formatActiveDocument();
      if (canRun) {
        $("btnLangRun").onclick = () => runFile(tab.path);
      }
      $("btnLangSave").onclick = () => saveActiveFile();
      return;
    }

    bar.classList.add("hidden");
  }

  function renderLangStructureMapPane(tab, container) {
    if (!tab || !container) return;
    const isErl = isErlangFilePath(tab.path);
    const an = tab.langAnalysis;
    if (!an) {
      container.innerHTML = `<div class="lang-map-scroll"><div class="lang-map-card">構文と Lint を解析しています...</div></div>`;
      runLangAnalyzeNow(tab.path, tab.content);
      return;
    }

    const diags = an.diagnostics || [];
    const symbols = an.symbols || [];
    const ffiLinks = an.ffiLinks || [];
    const exportsTotal = an.exportsCount ?? symbols.filter((s) => s.exported).length;
    const errCount = diags.filter((d) => d.severity === "error").length;
    const warnCount = diags.length - errCount;

    const legendHTML = isErl
      ? `
        <span class="lang-legend-chip"><span class="tok-op">-module / -export</span> 属性宣言</span>
        <span class="lang-legend-chip"><span class="tok-fn">func_name</span>( ) 関数定義・呼出</span>
        <span class="lang-legend-chip"><span class="tok-mod">lists</span>: リモートモジュール</span>
        <span class="lang-legend-chip"><span class="tok-var">Variable</span> 束縛変数 (大文字開始)</span>
        <span class="lang-legend-chip"><span class="tok-atom">'atom' / ok / error</span> アトム</span>
        <span class="lang-legend-chip"><span class="tok-macro">?MACRO / #record</span> マクロ・レコード</span>
        <span class="lang-legend-chip"><span class="tok-interp">/utf8 /binary</span> Bitstring型指定</span>
        <span class="lang-legend-chip"><span class="tok-comment">_Unused / %</span> 無視変数・コメント</span>
      `
      : `
        <span class="lang-legend-chip"><span class="tok-kw">export / async / const</span> 予約語</span>
        <span class="lang-legend-chip"><span class="tok-fn">functionName</span>( ) 関数・メソッド</span>
        <span class="lang-legend-chip"><span class="tok-mod">Promise / JSON / console</span> 標準API</span>
        <span class="lang-legend-chip"><span class="tok-type">ClassName</span> クラス・型名</span>
        <span class="lang-legend-chip"><span class="tok-lbl">property</span>: オブジェクトキー</span>
        <span class="lang-legend-chip"><span class="tok-str">\`text</span> <span class="tok-interp">\${expr}</span><span class="tok-str">\`</span> テンプレート展開</span>
        <span class="lang-legend-chip"><span class="tok-regex">/pattern/gi</span> 正規表現</span>
      `;

    let diagsHTML = "";
    if (diags.length === 0) {
      diagsHTML = `
        <div style="padding:10px 12px;border-radius:5px;background:rgba(115,201,145,0.1);border:1px solid rgba(115,201,145,0.3);color:var(--ok-green);font-size:12px">
          ✓ 文法エラー・Lint 警告は検出されませんでした (${escapeHTML(an.engine || "")})
        </div>
      `;
    } else {
      diagsHTML = diags
        .map((d, idx) => {
          const ln = d.span?.start?.line || 1;
          const col = d.span?.start?.column || 1;
          const isErr = d.severity === "error";
          const qfButtons = (d.quickFixes || [])
            .map(
              (qf, qIdx) =>
                `<button class="fmb-btn primary" data-map-qf-diag="${idx}" data-map-qf-idx="${qIdx}">💡 ${escapeHTML(qf.title)}</button>`
            )
            .join("");
          return `
            <div class="lang-lint-item ${isErr ? "is-error" : ""}">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap">
                <span style="font-weight:600;color:${isErr ? "var(--err-red)" : "var(--warn-amber)"}">
                  ${isErr ? "✕ 構文エラー" : "⚠ Lint 指摘"} [${escapeHTML(d.code)}]
                </span>
                <button class="fmb-btn" data-map-jump-ln="${ln}" data-map-jump-col="${col}">Ln ${ln}, Col ${col} へ移動</button>
              </div>
              <div style="line-height:1.5;color:var(--text-main)">${escapeHTML(d.message)}</div>
              ${qfButtons ? `<div style="display:flex;gap:6px;flex-wrap:wrap">${qfButtons}</div>` : ""}
            </div>
          `;
        })
        .join("");
    }

    let ffiHTML = "";
    if (ffiLinks.length > 0) {
      ffiHTML = `
        <div class="lang-map-card">
          <div class="lang-map-card-hdr">
            <span>✦ Gleam <code>@external</code> FFI バインディング検証 (${ffiLinks.length})</span>
            <span style="font-size:11px;color:var(--text-muted)">クリックで Gleam 側定義を開く</span>
          </div>
          ${ffiLinks
            .map(
              (f) => `
              <div class="lang-sym-row" data-map-open-file="${escapeHTML(f.gleamFile)}" data-map-open-ln="${f.line || 1}">
                <div class="lang-sym-left">
                  <span class="lang-pill ${f.foundInTarget ? "ffi-ok" : "ffi-err"}">${f.foundInTarget ? "✓ Export済" : "✕ 未Export"}</span>
                  <span class="lang-sym-sig">${escapeHTML(f.targetFunc)}${isErl ? `/${f.arity}` : "()"}</span>
                  <span style="color:var(--text-dim);font-size:11px">← ${escapeHTML(f.gleamFile)}:${f.line || 1} (<code>pub fn ${escapeHTML(f.gleamFunction)}</code>)</span>
                </div>
                <span style="color:var(--info-blue);font-size:11px">開く →</span>
              </div>
            `
            )
            .join("")}
        </div>
      `;
    }

    const symRowsHTML = symbols.length === 0
      ? `<div style="color:var(--text-dim);font-size:12px;padding:6px 2px">関数・クラス・レコード定義はまだありません</div>`
      : symbols
          .map((s) => {
            const ico = s.kind === "class" || s.kind === "type" ? "◆"
              : s.kind === "record" ? "#"
              : s.kind === "macro" ? "?"
              : s.kind === "constant" ? "π"
              : "ƒ";
            const synSig = isErl ? highlightErlangLine(s.signature || s.name) : highlightJSLine(s.signature || s.name);
            const extraNote = s.clauses > 1 ? `${s.clauses} 関数節` : (s.doc || "");
            return `
              <div class="lang-sym-row" data-map-jump-ln="${s.line || 1}" data-map-jump-col="1">
                <div class="lang-sym-left">
                  <span style="color:${isErl ? "var(--beam-accent)" : "var(--js-text)"};font-weight:700">${ico}</span>
                  <span class="lang-pill ${s.exported ? "export" : "private"}">${s.exported ? "EXPORT" : "LOCAL"}</span>
                  <span class="lang-sym-sig">${synSig}</span>
                  ${extraNote ? `<span style="color:var(--text-dim);font-size:11px">— ${escapeHTML(extraNote)}</span>` : ""}
                </div>
                <span style="color:var(--text-dim);font-family:var(--editor-font);font-size:11px">Ln ${s.line}</span>
              </div>
            `;
          })
          .join("");

    container.innerHTML = `
      <div class="lang-map-scroll">
        <div class="lang-map-hero">
          <div class="lang-map-hero-top">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap">
              <span class="lang-badge-pill ${isErl ? "erl" : "js"}">${isErl ? "⚡ Erlang / OTP 解析サマリ" : "🟨 JavaScript / TypeScript 解析サマリ"}</span>
              <span style="font-size:11.5px;color:var(--text-muted)">エンジン: <strong>${escapeHTML(an.engine || "")}</strong></span>
            </div>
            <button class="fmb-btn" id="btnCloseLangMap">✕ マップを閉じる</button>
          </div>
          <div class="lang-map-stats">
            <div class="lang-stat-box">
              <span class="lang-stat-label">${isErl ? "モジュール名" : "モジュール形式"}</span>
              <span class="lang-stat-val">${escapeHTML(isErl ? (an.moduleName || "(未宣言)") : (an.moduleKind || "Script"))}</span>
            </div>
            <div class="lang-stat-box">
              <span class="lang-stat-label">公開 Export 数</span>
              <span class="lang-stat-val" style="color:var(--ok-green)">${exportsTotal}</span>
            </div>
            <div class="lang-stat-box">
              <span class="lang-stat-label">定義シンボル数</span>
              <span class="lang-stat-val">${symbols.length}</span>
            </div>
            <div class="lang-stat-box">
              <span class="lang-stat-label">構文エラー / Lint</span>
              <span class="lang-stat-val" style="color:${errCount > 0 ? "var(--err-red)" : warnCount > 0 ? "var(--warn-amber)" : "var(--ok-green)"}">
                ${errCount} エラー / ${warnCount} 警告
              </span>
            </div>
          </div>
        </div>

        <div class="lang-map-card">
          <div class="lang-map-card-hdr">
            <span>🎨 シンタックス色分けガイド (${isErl ? "Erlang / BEAM" : "JavaScript / ESM"})</span>
            <span style="font-size:11px;color:var(--text-dim)">Ctrl+/ で ${isErl ? "% " : "// "} コメント切替</span>
          </div>
          <div class="lang-legend-grid">${legendHTML}</div>
        </div>

        <div class="lang-map-card">
          <div class="lang-map-card-hdr">
            <span>🛡 文法チェック &amp; Lint 診断 (${diags.length})</span>
            ${diags.length > 0 ? `<span style="font-size:11px;color:var(--text-muted)">ワンクリックで修正または該当行へ移動</span>` : ""}
          </div>
          ${diagsHTML}
        </div>

        ${ffiHTML}

        <div class="lang-map-card">
          <div class="lang-map-card-hdr">
            <span>🧭 モジュール構造・シンボル一覧 (${symbols.length})</span>
            <span style="font-size:11px;color:var(--text-muted)">行クリックでジャンプ</span>
          </div>
          ${symRowsHTML}
        </div>
      </div>
    `;

    const closeBtn = container.querySelector("#btnCloseLangMap");
    if (closeBtn) {
      closeBtn.onclick = () => {
        state.splitOpen = false;
        state.secondaryMode = "file";
        renderFileModeBar(tab);
        renderSecondarySplit();
      };
    }

    container.querySelectorAll("[data-map-jump-ln]").forEach((el) => {
      el.addEventListener("click", (ev) => {
        ev.stopPropagation();
        const ln = parseInt(el.dataset.mapJumpLn, 10) || 1;
        const col = parseInt(el.dataset.mapJumpCol, 10) || 1;
        jumpToLineCol(ln, col);
      });
    });

    container.querySelectorAll("[data-map-open-file]").forEach((el) => {
      el.addEventListener("click", () => {
        const f = el.dataset.mapOpenFile;
        const ln = parseInt(el.dataset.mapOpenLn, 10) || 1;
        if (f) openFile(f, ln, 1);
      });
    });

    container.querySelectorAll("[data-map-qf-diag]").forEach((btn) => {
      btn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        const dIdx = parseInt(btn.dataset.mapQfDiag, 10);
        const qIdx = parseInt(btn.dataset.mapQfIdx, 10);
        const fix = diags[dIdx]?.quickFixes?.[qIdx];
        if (fix) applyQuickFix(fix, tab.path);
      });
    });
  }

  function switchCsvMode(tab, nextMode) {
    if (!tab || tab.csvMode === nextMode) return;
    if (tab.csvMode === "raw") {
      tab.content = textarea.value;
    }
    tab.csvMode = nextMode;
    if (nextMode === "raw") {
      textarea.value = tab.content;
      updateWorkspaceSurface(tab);
      renderEditorLayer();
      textarea.focus();
      updateCursorStatus();
    } else {
      textarea.value = "";
      updateWorkspaceSurface(tab);
    }
  }

  // -------------------- PDF REFERENCE VIEWER --------------------
  function renderPdfSurface(tab) {
    const box = $("specialFileView");
    const sizeTxt = formatBytes(tab.fileMeta?.size || 0);
    const pagesTxt = tab.fileMeta?.pdfPages ? `約 ${tab.fileMeta.pdfPages} ページ` : "PDF ドキュメント";
    const rawUrl = `/api/files/raw?path=${encodeURIComponent(tab.path)}&v=${tab.rawBust || 1}`;

    box.innerHTML = `
      <div class="sfv-toolbar">
        <div class="sfv-title-group">
          <span style="font-size:15px">📕</span>
          <strong>${escapeHTML(tab.path)}</strong>
          <span class="sfv-pill">${escapeHTML(pagesTxt)}</span>
          <span class="sfv-pill">${escapeHTML(sizeTxt)}</span>
          <span class="sfv-pill safe">✓ 内蔵 PDF ビューア</span>
        </div>
        <div class="sfv-title-group">
          <button class="fmb-btn" id="btnPdfReload">↻ 再読み込み</button>
          <button class="fmb-btn" id="btnPdfHex" title="PDF のバイナリ・構造を Hex エディタで表示・編集">🔢 Hex バイナリ編集</button>
          <button class="fmb-btn" id="btnPdfReveal">📂 エクスプローラーで表示</button>
        </div>
      </div>
      <div class="pdf-frame-wrap">
        <iframe class="pdf-viewer-frame" src="${rawUrl}" title="${escapeHTML(tab.path)}"></iframe>
      </div>
    `;

    $("btnPdfReload").onclick = () => {
      tab.rawBust = Date.now();
      renderPdfSurface(tab);
    };
    $("btnPdfHex").onclick = () => openFile(tab.path, 0, 1, { forceHex: true });
    $("btnPdfReveal").onclick = () => revealInExplorer(tab.path);
  }

  // -------------------- IMAGE VIEWER --------------------
  function renderImageSurface(tab) {
    const box = $("specialFileView");
    const sizeTxt = formatBytes(tab.fileMeta?.size || 0);
    const rawUrl = `/api/files/raw?path=${encodeURIComponent(tab.path)}&v=${tab.rawBust || 1}`;

    box.innerHTML = `
      <div class="sfv-toolbar">
        <div class="sfv-title-group">
          <span style="font-size:15px">🖼</span>
          <strong>${escapeHTML(tab.path)}</strong>
          <span class="sfv-pill" id="imgDimPill">読み込み中...</span>
          <span class="sfv-pill">${escapeHTML(sizeTxt)}</span>
        </div>
        <div class="sfv-title-group">
          <button class="fmb-btn" id="btnImgHex">🔢 Hex バイナリ編集</button>
          <button class="fmb-btn" id="btnImgReveal">📂 エクスプローラーで表示</button>
        </div>
      </div>
      <div class="image-viewer-stage">
        <img id="sfvImagePreview" src="${rawUrl}" alt="${escapeHTML(tab.path)}" />
      </div>
    `;

    const imgEl = $("sfvImagePreview");
    imgEl.onload = () => {
      const pill = $("imgDimPill");
      if (pill) pill.textContent = `${imgEl.naturalWidth} × ${imgEl.naturalHeight} px`;
    };
    $("btnImgHex").onclick = () => openFile(tab.path, 0, 1, { forceHex: true });
    $("btnImgReveal").onclick = () => revealInExplorer(tab.path);
  }

  // -------------------- ZERO-FREEZE PE EXECUTABLE & PAGINATED HEX EDITOR --------------------
  async function loadHexPage(tab, targetOffset, rerender = true) {
    const total = tab.hexTotalSize || tab.fileMeta?.size || 0;
    let aligned = Math.max(0, Math.floor((targetOffset || 0) / 16) * 16);
    if (total > 0 && aligned >= total) {
      aligned = Math.max(0, Math.floor((total - 1) / HEX_PAGE_SIZE) * HEX_PAGE_SIZE);
    }
    const slice = await api(`/api/files/hex?path=${encodeURIComponent(tab.path)}&offset=${aligned}&length=${HEX_PAGE_SIZE}`);
    tab.hexOffset = slice.offset || 0;
    tab.hexTotalSize = slice.totalSize || 0;
    tab.hexBytes = slice.bytes || [];
    tab.hexPendingNibble = null;
    if (
      tab.hexSelectedOffset === undefined ||
      tab.hexSelectedOffset < tab.hexOffset ||
      tab.hexSelectedOffset >= tab.hexOffset + Math.max(1, tab.hexBytes.length)
    ) {
      tab.hexSelectedOffset = tab.hexOffset;
    }
    if (rerender && state.activePath === tab.path) {
      renderBinaryHexSurface(tab);
    }
  }

  function getEffectiveHexByte(tab, absOffset) {
    if (tab.hexPatches && tab.hexPatches.has(absOffset)) {
      return tab.hexPatches.get(absOffset);
    }
    const rel = absOffset - (tab.hexOffset || 0);
    if (tab.hexBytes && rel >= 0 && rel < tab.hexBytes.length) {
      return tab.hexBytes[rel];
    }
    return 0;
  }

  function setHexBytePatch(tab, absOffset, newByteVal) {
    if (!tab.hexPatches) tab.hexPatches = new Map();
    const clamped = Math.max(0, Math.min(255, newByteVal | 0));
    const rel = absOffset - (tab.hexOffset || 0);
    const orig = (tab.hexBytes && rel >= 0 && rel < tab.hexBytes.length) ? tab.hexBytes[rel] : -1;
    if (clamped === orig) {
      tab.hexPatches.delete(absOffset);
    } else {
      tab.hexPatches.set(absOffset, clamped);
    }
  }

  function computeHexSearchMatches(tab) {
    const q = (tab.hexSearch || "").trim();
    const matchSet = new Set();
    if (!q || !tab.hexBytes || tab.hexBytes.length === 0) return matchSet;

    // Detect hex sequence (e.g. "4D 5A" or "0x4d 0x5a") vs ASCII string (e.g. "MZ" or "This program")
    let pattern = null;
    if (/^(0x)?[0-9a-fA-F]{2}(\s+(0x)?[0-9a-fA-F]{2})*$/.test(q) && (q.includes(" ") || q.toLowerCase().startsWith("0x"))) {
      pattern = q.split(/\s+/).map((tok) => parseInt(tok.replace(/^0x/i, ""), 16));
    } else {
      pattern = Array.from(q).map((ch) => ch.charCodeAt(0) & 0xff);
    }
    if (!pattern || pattern.length === 0) return matchSet;

    const len = tab.hexBytes.length;
    for (let i = 0; i <= len - pattern.length; i++) {
      let ok = true;
      for (let k = 0; k < pattern.length; k++) {
        if (getEffectiveHexByte(tab, tab.hexOffset + i + k) !== pattern[k]) {
          ok = false;
          break;
        }
      }
      if (ok) {
        for (let k = 0; k < pattern.length; k++) {
          matchSet.add(tab.hexOffset + i + k);
        }
      }
    }
    return matchSet;
  }

  function renderBinaryHexSurface(tab) {
    const box = $("specialFileView");
    if (!tab.hexBytes) {
      box.innerHTML = `<div style="padding:20px;color:var(--text-muted)">バイナリスライスを読み込み中...</div>`;
      loadHexPage(tab, tab.hexOffset || 0, true);
      return;
    }

    const total = tab.hexTotalSize || 0;
    const startOff = tab.hexOffset || 0;
    const sliceLen = tab.hexBytes.length;
    const endOff = sliceLen > 0 ? startOff + sliceLen - 1 : startOff;
    const patchCount = tab.hexPatches ? tab.hexPatches.size : 0;
    const pe = tab.fileMeta?.pe;
    const canReturnNormal = tab.forceHex && tab.fileKind !== "binary";

    const fmtHex8 = (n) => "0x" + Math.max(0, n).toString(16).toUpperCase().padStart(8, "0");
    const fmtByte = (b) => (b & 0xff).toString(16).toUpperCase().padStart(2, "0");
    const fmtAscii = (b) => (b >= 32 && b <= 126 ? String.fromCharCode(b) : ".");

    let peCardsHTML = `
      <div class="pe-kv-box">
        <span class="pe-kv-label">ファイルサイズ</span>
        <span class="pe-kv-val">${escapeHTML(formatBytes(total))} (${total.toLocaleString()} B)</span>
      </div>
    `;
    if (pe && pe.isPe) {
      peCardsHTML += `
        <div class="pe-kv-box">
          <span class="pe-kv-label">Windows PE アーキテクチャ</span>
          <span class="pe-kv-val" title="${escapeHTML(pe.architecture)}">${escapeHTML(pe.architecture)}</span>
        </div>
        <div class="pe-kv-box">
          <span class="pe-kv-label">サブシステム</span>
          <span class="pe-kv-val" title="${escapeHTML(pe.subsystem)}">${escapeHTML(pe.subsystem)}</span>
        </div>
        <div class="pe-kv-box">
          <span class="pe-kv-label">エントリーポイント / セクション</span>
          <span class="pe-kv-val" title="${escapeHTML((pe.sections || []).join(", "))}">${escapeHTML(pe.entryPoint || "COFF")} · ${(pe.sections || []).length} sections</span>
        </div>
      `;
    } else if (tab.fileMeta?.sha256) {
      peCardsHTML += `
        <div class="pe-kv-box" style="grid-column: span 2">
          <span class="pe-kv-label">SHA-256 チェックサム</span>
          <span class="pe-kv-val" title="${escapeHTML(tab.fileMeta.sha256)}">${escapeHTML(tab.fileMeta.sha256)}</span>
        </div>
      `;
    }

    const selOff = Math.max(startOff, Math.min(endOff, tab.hexSelectedOffset || startOff));
    tab.hexSelectedOffset = selOff;
    const selVal = sliceLen > 0 ? getEffectiveHexByte(tab, selOff) : 0;
    const selOrig = sliceLen > 0 ? tab.hexBytes[selOff - startOff] : 0;
    const matchSet = computeHexSearchMatches(tab);

    // Build 16-byte rows cleanly
    const rowsHTML = [];
    for (let r = 0; r < sliceLen; r += 16) {
      const rowOff = startOff + r;
      let hexCells = "";
      let asciiCells = "";
      for (let c = 0; c < 16; c++) {
        if (r + c < sliceLen) {
          const abs = rowOff + c;
          const val = getEffectiveHexByte(tab, abs);
          const isPatched = tab.hexPatches && tab.hexPatches.has(abs);
          const isSel = abs === selOff;
          const isMatch = matchSet.has(abs);
          const hCls = "hex-byte-cell"
            + (val === 0 ? " zero" : "")
            + (isPatched ? " patched" : "")
            + (isSel ? " selected" : "")
            + (isMatch ? " match" : "");
          const aCls = "hex-ascii-cell"
            + (val < 32 || val > 126 ? " nonprint" : "")
            + (isPatched ? " patched" : "")
            + (isSel ? " selected" : "");
          const displayHex = isSel && tab.hexPendingNibble !== null
            ? tab.hexPendingNibble.toUpperCase() + "_"
            : fmtByte(val);
          hexCells += `<span class="${hCls}" data-hex-off="${abs}">${displayHex}</span>`;
          asciiCells += `<span class="${aCls}" data-hex-off="${abs}">${escapeHTML(fmtAscii(val))}</span>`;
        } else {
          hexCells += `<span>  </span>`;
          asciiCells += `<span> </span>`;
        }
      }
      rowsHTML.push(`
        <div class="hex-data-row">
          <span class="hex-offset-col">${rowOff.toString(16).toUpperCase().padStart(8, "0")}</span>
          <div class="hex-bytes-col">${hexCells}</div>
          <div class="hex-ascii-col">${asciiCells}</div>
        </div>
      `);
    }

    box.innerHTML = `
      <div class="sfv-toolbar">
        <div class="sfv-title-group">
          ${canReturnNormal ? `<button class="fmb-btn" id="btnHexBackNormal">← 通常ビューに戻る</button>` : ""}
          <span style="font-size:15px">${pe?.isPe ? "⚙" : "🔢"}</span>
          <strong>${escapeHTML(tab.path)}</strong>
          <span class="sfv-pill safe">🛡 フリーズ防止・4KBページング読込</span>
          ${patchCount > 0 ? `<span class="sfv-pill dirty">● 未保存の変更: ${patchCount} バイト</span>` : `<span class="sfv-pill">変更なし</span>`}
        </div>
        <div class="sfv-title-group">
          <button class="fmb-btn" id="btnHexDiscard" ${patchCount === 0 ? "disabled" : ""}>↺ 変更を破棄</button>
          <button class="fmb-btn primary" id="btnHexSave" ${patchCount === 0 ? "disabled" : ""}>💾 バイナリ変更を保存 (Ctrl+S)</button>
          <button class="fmb-btn" id="btnHexReveal">📂 エクスプローラーで表示</button>
        </div>
      </div>

      <div class="pe-summary-bar">${peCardsHTML}</div>

      <div class="hex-controls-bar">
        <div class="fmb-left">
          <button class="fmb-btn" id="btnHexFirst" ${startOff === 0 ? "disabled" : ""}>⏮ 先頭</button>
          <button class="fmb-btn" id="btnHexPrev" ${startOff === 0 ? "disabled" : ""}>◀ -4KB</button>
          <span class="sfv-pill">${fmtHex8(startOff)} – ${fmtHex8(endOff)} / ${fmtHex8(Math.max(0, total - 1))}</span>
          <button class="fmb-btn" id="btnHexNext" ${startOff + HEX_PAGE_SIZE >= total ? "disabled" : ""}>▶ +4KB</button>
          <button class="fmb-btn" id="btnHexLast" ${startOff + HEX_PAGE_SIZE >= total ? "disabled" : ""}>⏭ 末尾</button>
        </div>
        <div class="fmb-right">
          <input type="text" id="hexJumpInput" class="ide-input small" style="width:130px;font-family:var(--editor-font)" placeholder="Offset (例: 0x100)" />
          <button class="fmb-btn" id="btnHexJump">移動</button>
          <input type="text" id="hexSearchInput" class="ide-input small" style="width:165px;font-family:var(--editor-font)" placeholder="検索 (例: MZ / 4D 5A)" value="${escapeHTML(tab.hexSearch || "")}" />
        </div>
      </div>

      ${sliceLen > 0 ? `
      <div class="hex-edit-strip">
        <span>選択: <strong>${fmtHex8(selOff)}</strong> (${selOff})</span>
        <span style="color:var(--text-dim)">|</span>
        <span>元値: <code>0x${fmtByte(selOrig)}</code> ('${escapeHTML(fmtAscii(selOrig))}')</span>
        <span style="color:var(--text-dim)">|</span>
        <label>Hex(00-FF): <input type="text" id="hexSingleByteInput" class="ide-input small" maxlength="2" style="width:48px;text-align:center;font-family:var(--editor-font)" value="${fmtByte(selVal)}" /></label>
        <label>ASCII: <input type="text" id="hexSingleAsciiInput" class="ide-input small" maxlength="1" style="width:38px;text-align:center;font-family:var(--editor-font)" value="${selVal >= 32 && selVal <= 126 ? escapeHTML(String.fromCharCode(selVal)) : ""}" placeholder="·" /></label>
        <button class="fmb-btn primary" id="btnHexApplyByte">バイト変更</button>
        ${tab.hexPatches?.has(selOff) ? `<button class="fmb-btn" id="btnHexRevertByte">この1バイトを元に戻す</button>` : ""}
        <span style="color:var(--text-muted);font-size:11px;margin-left:auto">💡 セルをクリックして 0-9 / A-F キーで直接16進入力・矢印キーで移動可能</span>
      </div>` : ""}

      <div class="hex-scroll-area" id="hexGridScroll" tabindex="0">
        <div class="hex-header-row">
          <span>OFFSET</span>
          <span>00 01 02 03 04 05 06 07 08 09 0A 0B 0C 0D 0E 0F</span>
          <span style="padding-left:8px">ASCII</span>
        </div>
        ${sliceLen > 0 ? rowsHTML.join("") : `<div style="padding:18px;color:var(--text-dim)">(0 バイトの空ファイルです)</div>`}
      </div>
    `;

    $("stCursor").textContent = `Offset ${fmtHex8(selOff)}`;

    if (canReturnNormal) {
      $("btnHexBackNormal").onclick = () => openFile(tab.path, 0, 1, { forceHex: false });
    }
    $("btnHexReveal").onclick = () => revealInExplorer(tab.path);
    $("btnHexSave").onclick = () => saveActiveFile();
    $("btnHexDiscard").onclick = () => {
      tab.hexPatches?.clear();
      tab.hexPendingNibble = null;
      renderTabs();
      renderBinaryHexSurface(tab);
      toast("未保存のバイナリ変更を破棄しました");
    };

    $("btnHexFirst").onclick = () => loadHexPage(tab, 0, true);
    $("btnHexPrev").onclick = () => loadHexPage(tab, Math.max(0, startOff - HEX_PAGE_SIZE), true);
    $("btnHexNext").onclick = () => loadHexPage(tab, startOff + HEX_PAGE_SIZE, true);
    $("btnHexLast").onclick = () => loadHexPage(tab, Math.max(0, Math.floor(Math.max(0, total - 1) / HEX_PAGE_SIZE) * HEX_PAGE_SIZE), true);

    const doJump = async () => {
      const raw = ($("hexJumpInput").value || "").trim();
      if (!raw) return;
      const parsed = raw.toLowerCase().startsWith("0x") ? parseInt(raw, 16) : parseInt(raw, 10);
      if (!Number.isFinite(parsed) || parsed < 0) {
        toast("有効なオフセット (例: 0x100 または 256) を入力してください");
        return;
      }
      const clamped = Math.min(Math.max(0, total - 1), parsed);
      tab.hexSelectedOffset = clamped;
      const pageBase = Math.floor(clamped / HEX_PAGE_SIZE) * HEX_PAGE_SIZE;
      await loadHexPage(tab, pageBase, true);
    };
    $("btnHexJump").onclick = doJump;
    $("hexJumpInput").onkeydown = (e) => { if (e.key === "Enter") doJump(); };

    $("hexSearchInput").oninput = (e) => {
      tab.hexSearch = e.target.value;
      const nextMatches = computeHexSearchMatches(tab);
      box.querySelectorAll(".hex-byte-cell").forEach((el) => {
        const off = parseInt(el.dataset.hexOff, 10);
        el.classList.toggle("match", nextMatches.has(off));
      });
    };

    if (sliceLen > 0) {
      const applyManualByte = () => {
        const rawHex = ($("hexSingleByteInput").value || "").trim();
        if (!/^[0-9a-fA-F]{1,2}$/.test(rawHex)) {
          toast("00 〜 FF の16進数で入力してください");
          return;
        }
        setHexBytePatch(tab, selOff, parseInt(rawHex, 16));
        tab.hexPendingNibble = null;
        renderTabs();
        renderBinaryHexSurface(tab);
      };
      $("btnHexApplyByte").onclick = applyManualByte;
      $("hexSingleByteInput").onkeydown = (e) => { if (e.key === "Enter") applyManualByte(); };
      $("hexSingleAsciiInput").oninput = (e) => {
        const ch = e.target.value;
        if (ch && ch.length === 1) {
          $("hexSingleByteInput").value = fmtByte(ch.charCodeAt(0) & 0xff);
        }
      };
      $("hexSingleAsciiInput").onkeydown = (e) => { if (e.key === "Enter") applyManualByte(); };
      const btnRev = $("btnHexRevertByte");
      if (btnRev) {
        btnRev.onclick = () => {
          tab.hexPatches?.delete(selOff);
          tab.hexPendingNibble = null;
          renderTabs();
          renderBinaryHexSurface(tab);
        };
      }
    }

    const gridEl = $("hexGridScroll");
    gridEl.addEventListener("click", (e) => {
      const cell = e.target.closest("[data-hex-off]");
      if (!cell) return;
      const prevScroll = gridEl.scrollTop;
      tab.hexSelectedOffset = parseInt(cell.dataset.hexOff, 10);
      tab.hexPendingNibble = null;
      renderBinaryHexSurface(tab);
      const refreshedGrid = $("hexGridScroll");
      if (refreshedGrid) {
        refreshedGrid.scrollTop = prevScroll;
        refreshedGrid.focus({ preventScroll: true });
      }
    });

    gridEl.addEventListener("keydown", async (e) => {
      if (e.ctrlKey || e.metaKey || e.altKey || sliceLen === 0) return;
      const prevScroll = gridEl.scrollTop;

      // Direct Hex Nibble Typing (0-9, A-F)
      if (/^[0-9a-fA-F]$/.test(e.key)) {
        e.preventDefault();
        if (tab.hexPendingNibble === null) {
          tab.hexPendingNibble = e.key.toUpperCase();
        } else {
          const byteVal = parseInt(tab.hexPendingNibble + e.key, 16);
          setHexBytePatch(tab, selOff, byteVal);
          tab.hexPendingNibble = null;
          if (selOff + 1 < startOff + sliceLen) {
            tab.hexSelectedOffset = selOff + 1;
          }
          renderTabs();
        }
        renderBinaryHexSurface(tab);
        const g2 = $("hexGridScroll");
        if (g2) { g2.scrollTop = prevScroll; g2.focus({ preventScroll: true }); }
        return;
      }

      if (e.key === "Escape") {
        tab.hexPendingNibble = null;
        renderBinaryHexSurface(tab);
        return;
      }

      if (e.key === "Backspace" || e.key === "Delete") {
        e.preventDefault();
        tab.hexPendingNibble = null;
        if (tab.hexPatches?.has(selOff)) {
          tab.hexPatches.delete(selOff);
          renderTabs();
          renderBinaryHexSurface(tab);
          const g2 = $("hexGridScroll");
          if (g2) { g2.scrollTop = prevScroll; g2.focus({ preventScroll: true }); }
        }
        return;
      }

      const deltaMap = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -16, ArrowDown: 16 };
      if (deltaMap[e.key] !== undefined) {
        e.preventDefault();
        tab.hexPendingNibble = null;
        const nextOff = Math.max(0, Math.min(total - 1, selOff + deltaMap[e.key]));
        tab.hexSelectedOffset = nextOff;
        if (nextOff < startOff || nextOff >= startOff + sliceLen) {
          await loadHexPage(tab, Math.floor(nextOff / HEX_PAGE_SIZE) * HEX_PAGE_SIZE, true);
        } else {
          renderBinaryHexSurface(tab);
        }
        const g2 = $("hexGridScroll");
        if (g2) { g2.scrollTop = prevScroll; g2.focus({ preventScroll: true }); }
      }
    });
  }

  // -------------------- RAINBOW CSV PARSER, SERIALIZER & TABLE EDITOR --------------------
  function detectCSVSeparator(path, content) {
    if ((path || "").toLowerCase().endsWith(".tsv")) return "\t";
    const firstLine = (content || "").split(/\r?\n/)[0] || "";
    const tabs = (firstLine.match(/\t/g) || []).length;
    const commas = (firstLine.match(/,/g) || []).length;
    return tabs > commas ? "\t" : ",";
  }

  function parseCSVGrid(text, sep = ",") {
    if (!text) return [[""]];
    const rows = [];
    let curRow = [];
    let field = "";
    let inQuotes = false;
    const n = text.length;

    for (let i = 0; i < n; i++) {
      const ch = text[i];
      if (inQuotes) {
        if (ch === '"') {
          if (text[i + 1] === '"') {
            field += '"';
            i++;
          } else {
            inQuotes = false;
          }
        } else {
          field += ch;
        }
        continue;
      }

      if (ch === '"' && field.length === 0) {
        inQuotes = true;
        continue;
      }
      if (ch === sep) {
        curRow.push(field);
        field = "";
        continue;
      }
      if (ch === "\r") {
        if (text[i + 1] === "\n") i++;
        curRow.push(field);
        rows.push(curRow);
        curRow = [];
        field = "";
        continue;
      }
      if (ch === "\n") {
        curRow.push(field);
        rows.push(curRow);
        curRow = [];
        field = "";
        continue;
      }
      field += ch;
    }

    // Flush last row unless file ended cleanly on a trailing newline
    if (inQuotes || field.length > 0 || curRow.length > 0) {
      curRow.push(field);
      rows.push(curRow);
    }
    if (rows.length === 0) return [[""]];
    return rows;
  }

  function serializeCSVGrid(rows, sep = ",") {
    if (!rows || rows.length === 0) return "";
    const escapeCell = (val) => {
      const s = val == null ? "" : String(val);
      if (s.includes(sep) || s.includes('"') || s.includes("\n") || s.includes("\r")) {
        return '"' + s.replace(/"/g, '""') + '"';
      }
      return s;
    };
    return rows.map((row) => row.map(escapeCell).join(sep)).join("\n") + "\n";
  }

  function renderCsvTableSurface(tab) {
    const box = $("specialFileView");
    const sep = tab.csvSep || detectCSVSeparator(tab.path, tab.content);
    const grid = parseCSVGrid(tab.content, sep);
    const colCount = Math.max(1, grid.reduce((m, r) => Math.max(m, r.length), 0));

    // Normalize every row to colCount columns
    for (const r of grid) {
      while (r.length < colCount) r.push("");
    }
    const headerRow = grid[0] || new Array(colCount).fill("");
    const filterQ = (tab.csvFilter || "").toLowerCase().trim();

    const matchingIndices = [];
    for (let rIdx = 1; rIdx < grid.length; rIdx++) {
      if (!filterQ || grid[rIdx].some((cell) => cell.toLowerCase().includes(filterQ))) {
        matchingIndices.push(rIdx);
      }
    }

    const totalPages = Math.max(1, Math.ceil(matchingIndices.length / CSV_ROWS_PER_PAGE));
    tab.csvPage = Math.max(0, Math.min(tab.csvPage || 0, totalPages - 1));
    const pageStart = tab.csvPage * CSV_ROWS_PER_PAGE;
    const visibleRowIndices = matchingIndices.slice(pageStart, pageStart + CSV_ROWS_PER_PAGE);

    const legendHTML = headerRow
      .map(
        (h, cIdx) => `
          <span class="csv-legend-chip csv-c${cIdx % 8}">
            <strong>● C${cIdx + 1}:</strong> ${escapeHTML(h || `(列 ${cIdx + 1})`)}
          </span>
        `
      )
      .join("");

    const thsHTML = headerRow
      .map(
        (h, cIdx) => `
          <th style="border-top: 3px solid var(--csv-col-${cIdx % 8})">
            <div class="csv-th-inner">
              <span class="csv-col-badge csv-c${cIdx % 8}">C${cIdx + 1}</span>
              <input
                type="text"
                class="csv-hdr-input csv-c${cIdx % 8}"
                data-csv-r="0"
                data-csv-c="${cIdx}"
                value="${escapeHTML(h)}"
                placeholder="列名..."
              />
              ${colCount > 1 ? `<button class="csv-col-del" data-del-col="${cIdx}" title="この列 (C${cIdx + 1}) を削除">✕</button>` : ""}
            </div>
          </th>
        `
      )
      .join("");

    const trsHTML = visibleRowIndices
      .map((realRowIdx) => {
        const row = grid[realRowIdx];
        const tds = row
          .map(
            (val, cIdx) => `
              <td style="background: rgba(255,255,255,${cIdx % 2 === 0 ? "0.012" : "0"})">
                <input
                  type="text"
                  class="csv-cell-input csv-c${cIdx % 8}"
                  data-csv-r="${realRowIdx}"
                  data-csv-c="${cIdx}"
                  value="${escapeHTML(val)}"
                />
              </td>
            `
          )
          .join("");
        return `
          <tr>
            <td class="csv-rownum-cell">
              <div class="csv-rownum-wrap">
                <button class="csv-row-del" data-del-row="${realRowIdx}" title="行 #${realRowIdx} を削除">✕</button>
                <span>${realRowIdx}</span>
              </div>
            </td>
            ${tds}
          </tr>
        `;
      })
      .join("");

    const pagerHTML = totalPages > 1
      ? `
        <div class="sfv-toolbar" style="padding:4px 12px">
          <span style="color:var(--text-muted)">表示行: ${pageStart + 1} – ${Math.min(matchingIndices.length, pageStart + CSV_ROWS_PER_PAGE)} / 全 ${matchingIndices.length} 行</span>
          <div class="sfv-title-group">
            <button class="fmb-btn" id="btnCsvPrevPage" ${tab.csvPage === 0 ? "disabled" : ""}>◀ 前の200行</button>
            <span class="sfv-pill">ページ ${tab.csvPage + 1} / ${totalPages}</span>
            <button class="fmb-btn" id="btnCsvNextPage" ${tab.csvPage >= totalPages - 1 ? "disabled" : ""}>▶ 次の200行</button>
          </div>
        </div>
      `
      : "";

    box.innerHTML = `
      <div class="csv-legend-strip">${legendHTML}</div>
      ${pagerHTML}
      <div class="csv-table-scroll">
        <table class="csv-grid-table">
          <thead>
            <tr>
              <th class="csv-rownum-hdr">#</th>
              ${thsHTML}
            </tr>
          </thead>
          <tbody>
            ${trsHTML || `<tr><td colspan="${colCount + 1}" style="padding:18px;color:var(--text-dim);text-align:center">${filterQ ? "条件に一致する行がありません" : "データ行がありません — 上部の「+ 行を追加」で追加できます"}</td></tr>`}
          </tbody>
        </table>
      </div>
    `;

    // Live cell mutation WITHOUT rebuilding table DOM so IME & cursor focus stay uninterrupted!
    box.querySelectorAll("input[data-csv-r]").forEach((inp) => {
      inp.addEventListener("input", () => {
        const r = parseInt(inp.dataset.csvR, 10);
        const c = parseInt(inp.dataset.csvC, 10);
        grid[r][c] = inp.value;
        tab.content = serializeCSVGrid(grid, sep);
        renderTabs();
        if (r === 0) {
          const chips = box.querySelectorAll(".csv-legend-chip");
          if (chips[c]) {
            chips[c].innerHTML = `<strong>● C${c + 1}:</strong> ${escapeHTML(inp.value || `(列 ${c + 1})`)}`;
          }
        }
        if (state.splitOpen && state.secondaryPath === tab.path) {
          renderSecondarySplit();
        }
      });

      inp.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.isComposing) {
          e.preventDefault();
          const r = parseInt(inp.dataset.csvR, 10);
          const c = parseInt(inp.dataset.csvC, 10);
          const next = box.querySelector(`input[data-csv-r="${r + 1}"][data-csv-c="${c}"]`);
          if (next) {
            next.focus();
            next.select();
          }
        }
      });
    });

    box.querySelectorAll("[data-del-row]").forEach((btn) => {
      btn.onclick = () => {
        const r = parseInt(btn.dataset.delRow, 10);
        grid.splice(r, 1);
        tab.content = serializeCSVGrid(grid, sep);
        renderTabs();
        renderFileModeBar(tab);
        renderCsvTableSurface(tab);
      };
    });

    box.querySelectorAll("[data-del-col]").forEach((btn) => {
      btn.onclick = async () => {
        const c = parseInt(btn.dataset.delCol, 10);
        const ok = await askConfirmModal({
          title: "CSV 列の削除",
          message: `列 C${c + 1} ('${headerRow[c] || ""}') をすべての行から削除しますか？`,
          okLabel: "列を削除",
          danger: true,
        });
        if (!ok) return;
        for (const row of grid) {
          row.splice(c, 1);
        }
        tab.content = serializeCSVGrid(grid, sep);
        renderTabs();
        renderFileModeBar(tab);
        renderCsvTableSurface(tab);
      };
    });

    const prevBtn = $("btnCsvPrevPage");
    if (prevBtn) prevBtn.onclick = () => { tab.csvPage--; renderCsvTableSurface(tab); };
    const nextBtn = $("btnCsvNextPage");
    if (nextBtn) nextBtn.onclick = () => { tab.csvPage++; renderCsvTableSurface(tab); };
  }

  // -------------------- STRICT RFC 8259 LIVE JSON VALIDATOR & TREE VIEW --------------------
  function offsetToLineCol(src, offset) {
    let line = 1;
    let col = 1;
    const lim = Math.max(0, Math.min(offset, src.length));
    for (let i = 0; i < lim; i++) {
      if (src[i] === "\n") {
        line++;
        col = 1;
      } else {
        col++;
      }
    }
    return { line, col };
  }

  function validateJSONStrict(src) {
    const n = src.length;
    let pos = 0;

    const fail = (atPos, message) => {
      const { line, col } = offsetToLineCol(src, atPos);
      return { valid: false, line, col, message };
    };

    const skipWS = () => {
      while (pos < n) {
        const c = src[pos];
        if (c === " " || c === "\t" || c === "\r" || c === "\n") {
          pos++;
          continue;
        }
        // Detect JS-style comments explicitly with crystal-clear Japanese explanation!
        if (c === "/" && (src[pos + 1] === "/" || src[pos + 1] === "*")) {
          throw fail(pos, "JSON 記法 (RFC 8259) ではコメント (// や /* */) は使用できません。コメントを削除してください。");
        }
        break;
      }
    };

    const parseString = (forKey = false) => {
      const startPos = pos;
      pos++; // consume opening '"'
      while (pos < n) {
        const ch = src[pos];
        if (ch === '"') {
          pos++;
          return;
        }
        if (ch === "\\") {
          pos++;
          if (pos >= n) {
            throw fail(startPos, "エスケープシーケンス (\\) の途中で文字列が終了しています。");
          }
          const esc = src[pos];
          if ('"\\/bfnrt'.includes(esc)) {
            pos++;
            continue;
          }
          if (esc === "u") {
            const hex4 = src.slice(pos + 1, pos + 5);
            if (!/^[0-9a-fA-F]{4}$/.test(hex4)) {
              throw fail(pos - 1, `無効な Unicode エスケープ '\\u${hex4}' です (4桁の16進数 \\uXXXX が必要です)。`);
            }
            pos += 5;
            continue;
          }
          throw fail(pos - 1, `無効なエスケープ文字 '\\${esc}' です (JSON で有効なのは \\", \\\\, \\/, \\b, \\f, \\n, \\r, \\t, \\uXXXX のみ)。`);
        }
        const code = ch.charCodeAt(0);
        if (code < 0x20) {
          if (ch === "\n" || ch === "\r") {
            throw fail(startPos, `${forKey ? "キー名" : "文字列"}がダブルクォート (") で閉じられないまま改行されています。`);
          }
          throw fail(pos, `文字列内に生の制御文字 (0x${code.toString(16).padStart(2, "0")}) は含められません (\\t や \\n にエスケープしてください)。`);
        }
        pos++;
      }
      throw fail(startPos, `${forKey ? "キー名" : "文字列"}の終端ダブルクォート (") がありません。`);
    };

    const parseNumber = () => {
      const startPos = pos;
      if (src[pos] === "-") pos++;
      if (pos >= n || src[pos] < "0" || src[pos] > "9") {
        throw fail(startPos, "数値の記法が不正です ('-' の後に数字がありません)。");
      }
      if (src[pos] === "0") {
        pos++;
        if (pos < n && src[pos] >= "0" && src[pos] <= "9") {
          throw fail(startPos, "JSON の数値では先頭のゼロ (例: 01) は許可されていません。");
        }
      } else {
        while (pos < n && src[pos] >= "0" && src[pos] <= "9") pos++;
      }
      if (pos < n && src[pos] === ".") {
        pos++;
        if (pos >= n || src[pos] < "0" || src[pos] > "9") {
          throw fail(pos - 1, "小数点 (.) の後には1桁以上の数字が必要です。");
        }
        while (pos < n && src[pos] >= "0" && src[pos] <= "9") pos++;
      }
      if (pos < n && (src[pos] === "e" || src[pos] === "E")) {
        pos++;
        if (pos < n && (src[pos] === "+" || src[pos] === "-")) pos++;
        if (pos >= n || src[pos] < "0" || src[pos] > "9") {
          throw fail(startPos, "指数表記 (e/E) の後には数字が必要です。");
        }
        while (pos < n && src[pos] >= "0" && src[pos] <= "9") pos++;
      }
    };

    const parseObject = () => {
      const openPos = pos;
      pos++; // '{'
      skipWS();
      if (pos < n && src[pos] === "}") {
        pos++;
        return;
      }
      while (true) {
        skipWS();
        if (pos >= n) {
          throw fail(openPos, "オブジェクト '{' が '}' で閉じられていません。");
        }
        const ch = src[pos];
        if (ch === "'") {
          throw fail(pos, "JSON ではシングルクォート (') は使用できません。キーはダブルクォート (\") で囲んでください。");
        }
        if (ch !== '"') {
          let j = pos;
          while (j < n && /[a-zA-Z0-9_$]/.test(src[j])) j++;
          const ident = src.slice(pos, j);
          if (ident) {
            throw fail(pos, `オブジェクトのキー '${ident}' がクォートされていません。"${ident}": のようにダブルクォートで囲んでください。`);
          }
          throw fail(pos, `オブジェクトのキー（"key"）が期待される位置に '${ch}' があります。`);
        }
        parseString(true);
        skipWS();
        if (pos >= n || src[pos] !== ":") {
          throw fail(pos, "オブジェクトのキーの後にはコロン (:) が必要です。");
        }
        pos++; // ':'
        skipWS();
        if (pos >= n) {
          throw fail(pos, "コロン (:) の後に値が記述されていません。");
        }
        parseValue();
        skipWS();
        if (pos >= n) {
          throw fail(openPos, "オブジェクト '{' が '}' で閉じられていません。");
        }
        if (src[pos] === "}") {
          pos++;
          return;
        }
        if (src[pos] === ",") {
          const commaPos = pos;
          pos++;
          skipWS();
          if (pos < n && src[pos] === "}") {
            throw fail(commaPos, "オブジェクト末尾のカンマ (,) は JSON 記法 (RFC 8259) では許可されていません。");
          }
          continue;
        }
        throw fail(pos, `プロパティの後にカンマ (,) または '}' が必要です ('${src[pos]}' が見つかりました)。`);
      }
    };

    const parseArray = () => {
      const openPos = pos;
      pos++; // '['
      skipWS();
      if (pos < n && src[pos] === "]") {
        pos++;
        return;
      }
      while (true) {
        skipWS();
        if (pos >= n) {
          throw fail(openPos, "配列 '[' が ']' で閉じられていません。");
        }
        parseValue();
        skipWS();
        if (pos >= n) {
          throw fail(openPos, "配列 '[' が ']' で閉じられていません。");
        }
        if (src[pos] === "]") {
          pos++;
          return;
        }
        if (src[pos] === ",") {
          const commaPos = pos;
          pos++;
          skipWS();
          if (pos < n && src[pos] === "]") {
            throw fail(commaPos, "配列末尾のカンマ (,) は JSON 記法 (RFC 8259) では許可されていません。");
          }
          continue;
        }
        throw fail(pos, `配列要素の後にカンマ (,) または ']' が必要です ('${src[pos]}' が見つかりました)。`);
      }
    };

    const parseValue = () => {
      skipWS();
      if (pos >= n) {
        throw fail(pos, "JSON の値が期待される位置でファイルが終了しています。");
      }
      const ch = src[pos];
      if (ch === "{") return parseObject();
      if (ch === "[") return parseArray();
      if (ch === '"') return parseString(false);
      if (ch === "'") {
        throw fail(pos, "JSON ではシングルクォート (') は使用できません。文字列はダブルクォート (\") で囲んでください。");
      }
      if (ch === "+") {
        throw fail(pos, "JSON の数値では先頭のプラス記号 (+) は使用できません。");
      }
      if (ch === "-" || (ch >= "0" && ch <= "9")) return parseNumber();
      if (src.startsWith("true", pos) && !/[a-zA-Z0-9_$]/.test(src[pos + 4] || "")) {
        pos += 4;
        return;
      }
      if (src.startsWith("false", pos) && !/[a-zA-Z0-9_$]/.test(src[pos + 5] || "")) {
        pos += 5;
        return;
      }
      if (src.startsWith("null", pos) && !/[a-zA-Z0-9_$]/.test(src[pos + 4] || "")) {
        pos += 4;
        return;
      }

      let j = pos;
      while (j < n && /[a-zA-Z0-9_$]/.test(src[j])) j++;
      const ident = src.slice(pos, j);
      if (ident === "undefined") {
        throw fail(pos, "'undefined' は JSON では無効です。null を使用するかプロパティ自体を省略してください。");
      }
      if (ident === "NaN" || ident === "Infinity") {
        throw fail(pos, `'${ident}' は JSON (RFC 8259) では無効な数値リテラルです。`);
      }
      if (ident === "True" || ident === "False" || ident === "None") {
        throw fail(pos, `'${ident}' は無効です。小文字の true / false / null を使用してください。`);
      }
      if (ident) {
        throw fail(pos, `不正なトークン '${ident}' です (文字列の場合は "${ident}" のようにダブルクォートで囲んでください)。`);
      }
      throw fail(pos, `予期しない文字 '${ch}' があります。`);
    };

    try {
      // Optional UTF-8 BOM check
      if (src.charCodeAt(0) === 0xfeff) {
        return fail(0, "先頭に UTF-8 BOM (0xFEFF) が含まれています。RFC 8259 JSON では BOM なしの UTF-8 を使用してください。");
      }
      skipWS();
      if (pos >= n) {
        return fail(0, "JSON が空です。オブジェクト {...} や配列 [...] などの JSON 値を記述してください。");
      }
      parseValue();
      skipWS();
      if (pos < n) {
        return fail(pos, `ルートの JSON 値の後に余分な文字 '${src[pos]}' があります (1ファイルにつき1つのルート要素のみ有効です)。`);
      }
      const parsed = JSON.parse(src);
      let summary = typeof parsed;
      if (parsed === null) summary = "null";
      else if (Array.isArray(parsed)) summary = `Array (${parsed.length} 要素)`;
      else if (typeof parsed === "object") summary = `Object (${Object.keys(parsed).length} プロパティ)`;
      else if (typeof parsed === "string") summary = `String (${parsed.length} 文字)`;
      else if (typeof parsed === "number") summary = `Number (${parsed})`;
      else if (typeof parsed === "boolean") summary = `Boolean (${parsed})`;
      return { valid: true, value: parsed, summary };
    } catch (errObj) {
      if (errObj && errObj.valid === false) return errObj;
      return fail(pos, errObj?.message || "JSON 構文エラー");
    }
  }

  function updateJSONValidationForTab(tab) {
    if (!tab || tab.fileKind !== "json") return;
    const st = validateJSONStrict(tab.content || "");
    tab.jsonStatus = st;
    if (st.valid) {
      delete state.clientDiagnostics[tab.path];
    } else {
      state.clientDiagnostics[tab.path] = [
        {
          file: tab.path,
          severity: "error",
          code: "JSON_SYNTAX",
          message: st.message,
          span: {
            start: { line: st.line, column: st.col },
            end: { line: st.line, column: st.col + 1 },
          },
        },
      ];
    }
    renderFileModeBar(tab);
    renderDiagnostics();
  }

  function buildJSONTreeHTML(val, keyLabel, depth) {
    const keyHTML = keyLabel !== null
      ? `<span class="tok-lbl">"${escapeHTML(String(keyLabel))}"</span>: `
      : "";
    if (val === null) {
      return `<div>${keyHTML}<span class="tok-kw">null</span></div>`;
    }
    if (typeof val === "boolean") {
      return `<div>${keyHTML}<span class="tok-kw">${val}</span></div>`;
    }
    if (typeof val === "number") {
      return `<div>${keyHTML}<span class="tok-num">${val}</span></div>`;
    }
    if (typeof val === "string") {
      return `<div>${keyHTML}<span class="tok-str">"${escapeHTML(val)}"</span></div>`;
    }
    if (Array.isArray(val)) {
      if (val.length === 0) return `<div>${keyHTML}[]</div>`;
      const openAttr = depth < 2 ? " open" : "";
      const children = val.slice(0, 200).map((item, idx) => buildJSONTreeHTML(item, idx, depth + 1)).join("");
      return `
        <details${openAttr}>
          <summary class="json-tree-summary">${keyHTML}<span style="color:var(--text-muted)">Array [${val.length}]</span></summary>
          <div class="json-tree-node">${children}</div>
        </details>
      `;
    }
    if (typeof val === "object") {
      const keys = Object.keys(val);
      if (keys.length === 0) return `<div>${keyHTML}{}</div>`;
      const openAttr = depth < 2 ? " open" : "";
      const children = keys.slice(0, 200).map((k) => buildJSONTreeHTML(val[k], k, depth + 1)).join("");
      return `
        <details${openAttr}>
          <summary class="json-tree-summary">${keyHTML}<span style="color:var(--text-muted)">Object {${keys.length}}</span></summary>
          <div class="json-tree-node">${children}</div>
        </details>
      `;
    }
    return `<div>${keyHTML}${escapeHTML(String(val))}</div>`;
  }

  // ==================== HEX PACKAGE MANAGER (VS CODE EXTENSIONS MARKETPLACE) ====================
  async function loadPackageCatalog() {
    const res = await api("/api/packages/catalog");
    state.pkgCatalog = res.catalog || [];
    renderInstalledPackages();
    renderCatalogPackages();
  }

  function findOrBuildPackageMeta(pkgName) {
    const found = state.pkgCatalog.find((p) => p.name === pkgName);
    if (found) return found;

    const constraint = state.config.dependencies?.[pkgName] || state.config.devDependencies?.[pkgName] || ">= 1.0.0";
    const isDev = Boolean(state.config.devDependencies?.[pkgName]);
    return {
      name: pkgName,
      displayName: pkgName,
      version: constraint.replace(/[^0-9.]/g, "").slice(0, 8) || "1.0.0",
      constraint,
      publisher: "hex.pm community",
      verified: false,
      downloads: "—",
      rating: "—",
      license: "Apache-2.0 / MIT",
      gleamVersion: ">= 1.0.0",
      repository: `https://hex.pm/packages/${pkgName}`,
      hexUrl: `https://hex.pm/packages/${pkgName}`,
      targetSupport: "universal",
      targetNotes: "gleam.toml に手動定義されているパッケージです。",
      category: isDev ? "Dev Dependency" : "Custom Dependency",
      tags: [pkgName, "hex"],
      iconGlyph: "📦",
      iconColor: "#3d4f66",
      description: `gleam.toml に登録されているカスタム依存パッケージ (${constraint})。`,
      overview: `${pkgName} は現在のプロジェクトの gleam.toml (${isDev ? "[dev-dependencies]" : "[dependencies]"}) に登録されている Hex パッケージです。`,
      features: ["gleam.toml によるバージョン制約管理: " + constraint],
      primaryImport: `import ${pkgName.replace(/^gleam_/, "gleam/")}`,
      modules: [
        {
          path: pkgName.replace(/^gleam_/, "gleam/"),
          description: `${pkgName} のメインモジュール`,
          signatures: [`import ${pkgName.replace(/^gleam_/, "gleam/")}`],
        },
      ],
      exampleTitle: `${pkgName} のインポート例`,
      exampleCode: `import ${pkgName.replace(/^gleam_/, "gleam/")}\n\npub fn main() {\n  Nil\n}\n`,
      packageDeps: ["gleam_stdlib"],
      changelog: [],
    };
  }

  function getInstallState(pkgName) {
    if (state.config.dependencies?.[pkgName]) {
      return { installed: true, dev: false, constraint: state.config.dependencies[pkgName] };
    }
    if (state.config.devDependencies?.[pkgName]) {
      return { installed: true, dev: true, constraint: state.config.devDependencies[pkgName] };
    }
    return { installed: false, dev: false, constraint: "" };
  }

  function targetLabelInfo(support) {
    if (support === "erlang") return { cls: "beam", short: "BEAM", full: "⚡ BEAM (Erlang/OTP) 専用" };
    if (support === "javascript") return { cls: "js", short: "JS", full: "🟨 JavaScript (ESM) 専用" };
    return { cls: "universal", short: "BOTH", full: "🌐 Universal (BEAM + JavaScript 両対応)" };
  }

  function createSidebarExtensionCard(pkg, inst) {
    const card = document.createElement("div");
    const isSelected = state.activePath === `pkg:${pkg.name}`;
    card.className = "ext-card" + (isSelected ? " selected" : "");

    const tInfo = targetLabelInfo(pkg.targetSupport);
    const verifiedHTML = pkg.verified ? '<span class="ext-verified" title="公式 / 認証済みパブリッシャー">✓</span>' : "";
    const actionHTML = inst.installed
      ? `<span class="ext-installed-tag">${inst.dev ? "✓ Dev追加済" : "✓ 追加済"}</span>`
      : `<button class="ext-install-btn" title="gleam.toml の dependencies に追加">追加</button>`;

    card.innerHTML = `
      <div class="ext-icon-tile" style="background:${escapeHTML(pkg.iconColor || "#3b5998")}">${escapeHTML(pkg.iconGlyph || "📦")}</div>
      <div class="ext-card-main">
        <div class="ext-card-title-row">
          <span class="ext-card-name">${escapeHTML(pkg.displayName || pkg.name)}</span>
          <span class="ext-card-dl">${pkg.downloads && pkg.downloads !== "—" ? "⬇ " + escapeHTML(pkg.downloads) : "v" + escapeHTML(pkg.version)}</span>
        </div>
        <div style="display:flex;align-items:center;gap:5px;font-size:10.5px;color:var(--text-dim)">
          <span style="font-family:var(--editor-font)">${escapeHTML(pkg.name)}</span>
          <span>·</span>
          <span>v${escapeHTML(pkg.version)}</span>
          <span class="target-pill ${tInfo.cls}" style="font-size:9.5px;padding:0 5px;margin-left:auto">${tInfo.short}</span>
        </div>
        <div class="ext-card-desc">${escapeHTML(pkg.description)}</div>
        <div class="ext-card-footer">
          <span class="ext-publisher">${verifiedHTML}<span>${escapeHTML(pkg.publisher || "hex.pm")}</span></span>
          ${actionHTML}
        </div>
      </div>
    `;

    const installBtn = card.querySelector(".ext-install-btn");
    if (installBtn) {
      installBtn.onclick = (e) => {
        e.stopPropagation();
        updatePackage(pkg.name, pkg.constraint, false, false);
      };
    }

    card.onclick = () => openPackageDetail(pkg.name);
    return card;
  }

  function renderInstalledPackages() {
    const box = $("installedPkgs");
    if (!box) return;
    box.innerHTML = "";
    const entries = [
      ...Object.keys(state.config.dependencies || {}),
      ...Object.keys(state.config.devDependencies || {}),
    ];
    const countEl = $("installedPkgCount");
    if (countEl) countEl.textContent = String(entries.length);

    for (const name of entries) {
      const pkg = findOrBuildPackageMeta(name);
      const inst = getInstallState(name);
      box.appendChild(createSidebarExtensionCard(pkg, inst));
    }
    if (entries.length === 0) {
      box.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim);padding:4px">まだパッケージが追加されていません</div>';
    }
  }

  function renderCatalogPackages() {
    const box = $("catalogPkgs");
    if (!box) return;
    box.innerHTML = "";
    const q = ($("pkgSearchInput").value || "").toLowerCase().trim();

    let shown = 0;
    for (const pkg of state.pkgCatalog) {
      const inst = getInstallState(pkg.name);
      if (state.pkgFilter === "installed" && !inst.installed) continue;
      if (state.pkgFilter !== "all" && state.pkgFilter !== "installed" && pkg.targetSupport !== state.pkgFilter) continue;

      if (q) {
        const hay = [
          pkg.name,
          pkg.displayName,
          pkg.category,
          pkg.publisher,
          pkg.description,
          pkg.overview,
          ...(pkg.tags || []),
          ...(pkg.modules || []).map((m) => m.path),
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) continue;
      }

      shown++;
      box.appendChild(createSidebarExtensionCard(pkg, inst));
    }

    const countEl = $("catalogPkgCount");
    if (countEl) countEl.textContent = String(shown);
    if (shown === 0) {
      box.innerHTML = '<div style="font-size:11.5px;color:var(--text-dim);padding:8px">条件に一致するパッケージが見つかりません。</div>';
    }
  }

  function openPackageDetail(pkgName, subtab) {
    saveCurrentTabScroll();
    const tabPath = `pkg:${pkgName}`;
    let tab = state.tabs.find((t) => t.path === tabPath);
    if (!tab) {
      tab = {
        kind: "package",
        path: tabPath,
        pkgName,
      };
      state.tabs.push(tab);
    }
    if (subtab) state.activePkgSubtab = subtab;
    state.activePath = tabPath;

    setEditorOrPackageSurface(true);
    renderTabs();
    renderInstalledPackages();
    renderCatalogPackages();
    renderPackageDetailView(pkgName);
    $("stLang").textContent = "Hex Package";
  }

  function renderPackageDetailView(pkgName) {
    const pkg = findOrBuildPackageMeta(pkgName);
    const inst = getInstallState(pkg.name);
    const tInfo = targetLabelInfo(pkg.targetSupport);

    $("breadcrumbs").innerHTML = [
      "Hex.pm パッケージ",
      pkg.category || "Library",
      `${pkg.displayName || pkg.name} (v${pkg.version})`,
    ]
      .map((p) => `<span>${escapeHTML(p)}</span>`)
      .join('<span style="opacity:0.45">›</span>');

    const activeMode = state.config.target;
    const modeCompatible =
      pkg.targetSupport === "universal" || pkg.targetSupport === activeMode;

    const actionsHTML = inst.installed
      ? `
        <span class="ext-installed-tag" style="padding:6px 10px;font-size:12px">
          ✓ インストール済み (${inst.dev ? "dev-dependencies" : "dependencies"}: ${escapeHTML(inst.constraint)})
        </span>
        <button class="ext-btn-danger" id="extBtnUninstall">アンインストール (削除)</button>
      `
      : `
        <button class="ext-btn-primary" id="extBtnInstall">+ インストール (dependencies に追加)</button>
        <button class="ext-btn-secondary" id="extBtnInstallDev">+ Dev依存として追加 (dev-dependencies)</button>
      `;

    const subtab = state.activePkgSubtab || "details";
    let mainTabHTML = "";

    if (subtab === "details") {
      const overviewParagraphs = (pkg.overview || pkg.description || "")
        .split("\n\n")
        .map((p) => `<p class="ext-doc-p">${escapeHTML(p)}</p>`)
        .join("");

      const featuresHTML = (pkg.features || [])
        .map((f) => `<li>${escapeHTML(f)}</li>`)
        .join("");

      const modeWarningHTML = !modeCompatible
        ? `<div style="margin-top:8px">
             <button class="ext-btn-secondary" id="extBtnSwitchCompatibleMode">
               ⇄ このパッケージに対応する ${pkg.targetSupport === "erlang" ? "BEAM (Erlang) モード" : "JavaScript モード"} へ切り替える
             </button>
           </div>`
        : `<div style="margin-top:6px;color:var(--ok-green);font-size:12px">✓ 現在選択中のモード（${activeMode === "javascript" ? "JavaScript Mode" : "BEAM Mode"}）でそのまま利用可能です。</div>`;

      const tomlSnippet = `[dependencies]\n${pkg.name} = "${pkg.constraint}"`;

      mainTabHTML = `
        <div class="ext-doc-section">
          <h3>どんなパッケージ・拡張機能か（概要）</h3>
          ${overviewParagraphs}
        </div>

        ${featuresHTML ? `
        <div class="ext-doc-section">
          <h3>主な機能・特徴</h3>
          <ul class="ext-feature-list">${featuresHTML}</ul>
        </div>` : ""}

        <div class="ext-doc-section">
          <h3>ターゲットモード互換性（JavaScript モード / BEAM モード）</h3>
          <div class="ext-target-callout">
            <div style="font-weight:600;margin-bottom:4px">${tInfo.full}</div>
            <div>${escapeHTML(pkg.targetNotes || "")}</div>
            ${modeWarningHTML}
          </div>
        </div>

        <div class="ext-doc-section">
          <h3>クイックスタート（gleam.toml & インポート設定）</h3>
          <div class="ext-code-card">
            <div class="ext-code-hdr">
              <span>gleam.toml</span>
              <button class="mini-btn" id="extCopyTomlBtn">📋 コピー</button>
            </div>
            <pre class="ext-code-pre">${tomlSnippet.split("\n").map((l) => highlightTomlLine(l)).join("\n")}</pre>
          </div>
        </div>
      `;
    } else if (subtab === "modules") {
      const mods = pkg.modules || [];
      mainTabHTML = `
        <div class="ext-doc-section">
          <h3>提供モジュールと主要 API シグネチャ (${mods.length} モジュール)</h3>
          <p class="ext-doc-p">このパッケージをインストールすると、以下のモジュールを <code>import</code> して型補完・ホバー検査付きで利用できます。</p>
          <div style="display:flex;flex-direction:column;gap:12px">
            ${mods
              .map(
                (m, idx) => `
              <div class="ext-module-card">
                <div class="ext-code-hdr">
                  <strong style="color:var(--text-main);font-family:var(--editor-font)">import ${escapeHTML(m.path)}</strong>
                  <button class="mini-btn ext-copy-mod-btn" data-mod-import="import ${escapeHTML(m.path)}" data-idx="${idx}">📋 import をコピー</button>
                </div>
                <div style="padding:10px 14px;font-size:12.5px;color:var(--text-muted);border-bottom:1px solid var(--border)">
                  ${escapeHTML(m.description || "")}
                </div>
                <pre class="ext-code-pre">${(m.signatures || []).map((s) => highlightGleamLine(s)).join("\n")}</pre>
              </div>
            `
              )
              .join("")}
          </div>
        </div>
      `;
    } else if (subtab === "examples") {
      const code = pkg.exampleCode || "";
      mainTabHTML = `
        <div class="ext-doc-section">
          <h3>${escapeHTML(pkg.exampleTitle || pkg.name + " の実践サンプルコード")}</h3>
          <div class="ext-code-card">
            <div class="ext-code-hdr">
              <span>src/${escapeHTML(pkg.name)}_demo.gleam</span>
              <div style="display:flex;gap:6px">
                <button class="mini-btn" id="extBtnCopyExample">📋 コードをコピー</button>
                <button class="mini-btn" id="extBtnOpenExampleInEditor">✦ サンプルをエディタタブで開く</button>
              </div>
            </div>
            <pre class="ext-code-pre">${code.split("\n").map((l) => highlightGleamLine(l)).join("\n")}</pre>
          </div>
        </div>
      `;
    } else if (subtab === "changelog") {
      const deps = pkg.packageDeps || [];
      const logs = pkg.changelog || [];
      mainTabHTML = `
        <div class="ext-doc-section">
          <h3>依存パッケージ (${deps.length})</h3>
          ${
            deps.length === 0
              ? '<p class="ext-doc-p">外部パッケージ依存はありません（スタンドアロン動作）。</p>'
              : `<div class="ext-tag-cloud">
                  ${deps
                    .map(
                      (d) =>
                        `<button class="ext-btn-secondary ext-jump-dep" data-dep="${escapeHTML(d)}">📦 ${escapeHTML(d)}</button>`
                    )
                    .join("")}
                 </div>`
          }
        </div>

        <div class="ext-doc-section">
          <h3>リリース・変更履歴 (Changelog)</h3>
          ${
            logs.length === 0
              ? '<p class="ext-doc-p">変更履歴情報はありません。</p>'
              : logs
                  .map(
                    (lg) => `
                <div class="ext-module-card" style="margin-bottom:10px;padding:12px 14px">
                  <div style="display:flex;justify-content:space-between;margin-bottom:6px">
                    <strong>v${escapeHTML(lg.version)}</strong>
                    <span style="color:var(--text-dim);font-size:12px">${escapeHTML(lg.date)}</span>
                  </div>
                  <ul class="ext-feature-list">
                    ${(lg.changes || []).map((c) => `<li>${escapeHTML(c)}</li>`).join("")}
                  </ul>
                </div>
              `
                  )
                  .join("")
          }
        </div>
      `;
    }

    const beamSupported = pkg.targetSupport === "universal" || pkg.targetSupport === "erlang";
    const jsSupported = pkg.targetSupport === "universal" || pkg.targetSupport === "javascript";

    const container = $("packageDetailView");
    container.innerHTML = `
      <div class="ext-detail-container">
        <div class="ext-hero">
          <div class="ext-hero-icon" style="background:${escapeHTML(pkg.iconColor || "#3b5998")}">
            ${escapeHTML(pkg.iconGlyph || "📦")}
          </div>
          <div class="ext-hero-info">
            <div class="ext-hero-title-row">
              <span class="ext-hero-title">${escapeHTML(pkg.displayName || pkg.name)}</span>
              <span class="ext-pkg-id-pill">${escapeHTML(pkg.name)}</span>
              <span class="ext-pkg-id-pill">v${escapeHTML(pkg.version)}</span>
            </div>
            <div class="ext-meta-bar">
              <span>${pkg.verified ? '<strong style="color:var(--info-blue)">✓</strong> ' : ""}${escapeHTML(pkg.publisher || "hex.pm")}</span>
              <span class="ext-meta-sep">|</span>
              <span>⬇ ${escapeHTML(pkg.downloads || "—")} Downloads</span>
              <span class="ext-meta-sep">|</span>
              <span>★ ${escapeHTML(pkg.rating || "—")}</span>
              <span class="ext-meta-sep">|</span>
              <span>License: ${escapeHTML(pkg.license || "Apache-2.0")}</span>
              <span class="ext-meta-sep">|</span>
              <span class="target-pill ${tInfo.cls}">${tInfo.full}</span>
            </div>
            <div class="ext-hero-summary">${escapeHTML(pkg.description)}</div>
            <div class="ext-hero-actions">
              ${actionsHTML}
              <button class="ext-btn-secondary" id="extBtnSyncLatestPkg" title="Hex.pm からこのパッケージおよび依存ライブラリの最新定義を取得して適応">🔄 最新版を同期</button>
              <button class="ext-btn-secondary" id="extBtnCopyImport">📋 ${escapeHTML(pkg.primaryImport || "import " + pkg.name)} をコピー</button>
              <button class="ext-btn-secondary" id="extBtnTrySample">📄 サンプルコードをエディタで開く</button>
              <button class="ext-btn-secondary" id="extBtnEditToml">⚙ gleam.toml を表示</button>
            </div>
          </div>
        </div>

        <div class="ext-subtabs">
          <button class="ext-subtab ${subtab === "details" ? "active" : ""}" data-ext-tab="details">詳細 (Details)</button>
          <button class="ext-subtab ${subtab === "modules" ? "active" : ""}" data-ext-tab="modules">提供モジュール &amp; API (${(pkg.modules || []).length})</button>
          <button class="ext-subtab ${subtab === "examples" ? "active" : ""}" data-ext-tab="examples">実践サンプルコード</button>
          <button class="ext-subtab ${subtab === "changelog" ? "active" : ""}" data-ext-tab="changelog">依存関係 &amp; 更新履歴</button>
        </div>

        <div class="ext-body-grid">
          <div class="ext-doc-main">
            ${mainTabHTML}
          </div>

          <aside class="ext-meta-sidebar">
            <div class="ext-meta-group">
              <div class="ext-meta-title">ターゲットランタイム対応</div>
              <div class="ext-meta-kv">
                <span>⚡ BEAM (Erlang/OTP)</span>
                <strong style="color:${beamSupported ? "var(--ok-green)" : "var(--text-dim)"}">${beamSupported ? "✓ 対応" : "— 非対応"}</strong>
              </div>
              <div class="ext-meta-kv">
                <span>🟨 JavaScript (ESM)</span>
                <strong style="color:${jsSupported ? "var(--ok-green)" : "var(--text-dim)"}">${jsSupported ? "✓ 対応" : "— 非対応"}</strong>
              </div>
            </div>

            <div class="ext-meta-group">
              <div class="ext-meta-title">パッケージ仕様</div>
              <div class="ext-meta-kv"><span>Package ID</span><strong>${escapeHTML(pkg.name)}</strong></div>
              <div class="ext-meta-kv"><span>最新バージョン</span><strong>v${escapeHTML(pkg.version)}</strong></div>
              <div class="ext-meta-kv"><span>推奨制約</span><strong style="font-family:var(--editor-font);font-size:11px">${escapeHTML(pkg.constraint)}</strong></div>
              <div class="ext-meta-kv"><span>必要 Gleam</span><strong>${escapeHTML(pkg.gleamVersion || ">= 1.0.0")}</strong></div>
              <div class="ext-meta-kv"><span>ライセンス</span><strong>${escapeHTML(pkg.license || "Apache-2.0")}</strong></div>
              <div class="ext-meta-kv"><span>公開元</span><strong>${escapeHTML(pkg.publisher || "hex.pm")}</strong></div>
            </div>

            <div class="ext-meta-group">
              <div class="ext-meta-title">カテゴリー &amp; タグ</div>
              <div style="font-size:12px;margin-bottom:4px"><strong>${escapeHTML(pkg.category || "Library")}</strong></div>
              <div class="ext-tag-cloud">
                ${(pkg.tags || [])
                  .map((tag) => `<span class="ext-tag-chip" data-tag="${escapeHTML(tag)}">#${escapeHTML(tag)}</span>`)
                  .join("")}
              </div>
            </div>

            <div class="ext-meta-group">
              <div class="ext-meta-title">公開モジュール一覧</div>
              ${(pkg.modules || [])
                .map((m) => `<div style="font-family:var(--editor-font);font-size:11.5px;color:var(--info-blue)">${escapeHTML(m.path)}</div>`)
                .join("")}
            </div>

            <div class="ext-meta-group">
              <div class="ext-meta-title">レジストリ / リポジトリ</div>
              <div style="font-size:11.5px;color:var(--text-muted);word-break:break-all">${escapeHTML(pkg.hexUrl || "")}</div>
              <div style="font-size:11.5px;color:var(--text-dim);word-break:break-all">${escapeHTML(pkg.repository || "")}</div>
            </div>
          </aside>
        </div>
      </div>
    `;

    // Wire Detail Page interactive buttons
    container.querySelectorAll("[data-ext-tab]").forEach((btn) => {
      btn.onclick = () => {
        state.activePkgSubtab = btn.dataset.extTab;
        renderPackageDetailView(pkg.name);
      };
    });

    const btnInstall = $("extBtnInstall");
    if (btnInstall) btnInstall.onclick = () => updatePackage(pkg.name, pkg.constraint, false, false);

    const btnInstallDev = $("extBtnInstallDev");
    if (btnInstallDev) btnInstallDev.onclick = () => updatePackage(pkg.name, pkg.constraint, true, false);

    const btnUninstall = $("extBtnUninstall");
    if (btnUninstall) btnUninstall.onclick = () => updatePackage(pkg.name, "", inst.dev, true);

    const btnSyncLatestPkg = $("extBtnSyncLatestPkg");
    if (btnSyncLatestPkg) {
      btnSyncLatestPkg.onclick = () => syncExternalPackages({ upgradeLatest: true, silent: false });
    }

    const btnCopyImport = $("extBtnCopyImport");
    if (btnCopyImport) {
      btnCopyImport.onclick = () => {
        const imp = pkg.primaryImport || `import ${pkg.name}`;
        navigator.clipboard?.writeText(imp);
        toast(`コピーしました: ${imp}`);
      };
    }

    const openSampleInEditor = async () => {
      const samplePath = `examples/${pkg.name}_sample.gleam`;
      const header = `//// ${pkg.displayName || pkg.name} (v${pkg.version}) — サンプルコード\n//// Target Support: ${pkg.targetSupport}\n\n`;
      const res = await api("/api/files/write", {
        body: { path: samplePath, content: header + (pkg.exampleCode || ""), formatOnSave: false },
      });
      if (res.tree) state.tree = res.tree;
      renderFileTree();
      await openFile(samplePath);
      toast(`${samplePath} をエディタで開きました`);
    };

    const btnTrySample = $("extBtnTrySample");
    if (btnTrySample) btnTrySample.onclick = openSampleInEditor;

    const btnOpenExample2 = $("extBtnOpenExampleInEditor");
    if (btnOpenExample2) btnOpenExample2.onclick = openSampleInEditor;

    const btnCopyExample = $("extBtnCopyExample");
    if (btnCopyExample) {
      btnCopyExample.onclick = () => {
        navigator.clipboard?.writeText(pkg.exampleCode || "");
        toast("サンプルコードをクリップボードにコピーしました");
      };
    }

    const btnCopyToml = $("extCopyTomlBtn");
    if (btnCopyToml) {
      btnCopyToml.onclick = () => {
        navigator.clipboard?.writeText(`${pkg.name} = "${pkg.constraint}"`);
        toast("gleam.toml 設定行をコピーしました");
      };
    }

    const btnEditToml = $("extBtnEditToml");
    if (btnEditToml) btnEditToml.onclick = () => openFile("gleam.toml");

    const btnSwitchMode = $("extBtnSwitchCompatibleMode");
    if (btnSwitchMode) {
      btnSwitchMode.onclick = () => switchTargetMode(pkg.targetSupport === "erlang" ? "erlang" : "javascript");
    }

    container.querySelectorAll(".ext-copy-mod-btn").forEach((btn) => {
      btn.onclick = () => {
        navigator.clipboard?.writeText(btn.dataset.modImport);
        toast(`コピーしました: ${btn.dataset.modImport}`);
      };
    });

    container.querySelectorAll(".ext-jump-dep").forEach((btn) => {
      btn.onclick = () => openPackageDetail(btn.dataset.dep, "details");
    });

    container.querySelectorAll(".ext-tag-chip").forEach((chip) => {
      chip.onclick = () => {
        activateSidebar("packages");
        $("pkgSearchInput").value = chip.dataset.tag;
        renderCatalogPackages();
      };
    });
  }

  async function updatePackage(name, constraint, dev, remove) {
    const res = await api("/api/packages/update", { body: { name, constraint, dev, remove } });
    state.config = res.config;
    const tomlTab = state.tabs.find((t) => t.path === "gleam.toml");
    if (tomlTab && res.gleamToml) {
      tomlTab.content = res.gleamToml;
      tomlTab.savedContent = res.gleamToml;
      if (state.activePath === "gleam.toml") {
        applyActiveBufferUpdate(res.gleamToml, { markSaved: true });
      }
    }
    renderInstalledPackages();
    renderCatalogPackages();
    const cur = getActiveTab();
    if (cur && cur.kind === "package") {
      renderPackageDetailView(cur.pkgName);
    }
    toast(remove ? `${name} を gleam.toml から削除しました` : `${name} を gleam.toml (${dev ? "dev-dependencies" : "dependencies"}) に追加しました`);
    if (!remove) {
      // Immediately fetch & index the added package's real .gleam definitions from cache or Hex.pm!
      syncExternalPackages({ upgradeLatest: false, packages: [name], silent: true });
    }
  }

  function renderPkgSyncBanner() {
    const box = $("pkgSyncStatusBox");
    const syncBtn = $("btnSyncHexPackages");
    if (syncBtn) {
      syncBtn.disabled = state.pkgSyncing;
      syncBtn.textContent = state.pkgSyncing ? "⏳ 同期中..." : "🔄 最新同期";
    }
    if (!box) return;
    if (state.pkgSyncing) {
      box.classList.remove("hidden");
      box.innerHTML = `<span style="color:var(--info-blue)">⏳ Hex.pm / ローカルキャッシュから gleam_stdlib・外部ライブラリの最新文法と型定義を同期しています...</span>`;
      return;
    }
    if (!state.syncedPackages || state.syncedPackages.length === 0) {
      box.classList.add("hidden");
      return;
    }
    const totalMods = state.syncedPackages.reduce((acc, p) => acc + (p.moduleCount || 0), 0);
    const summary = state.syncedPackages
      .slice(0, 4)
      .map((p) => `${escapeHTML(p.name)}@${escapeHTML(p.version)}`)
      .join(", ");
    const more = state.syncedPackages.length > 4 ? ` +${state.syncedPackages.length - 4}` : "";
    box.classList.remove("hidden");
    box.innerHTML = `
      <div style="color:var(--ok-green);font-weight:600;margin-bottom:2px">✓ 最新外部ライブラリ定義 適応済み (${state.syncedPackages.length} pkgs / ${totalMods} modules)</div>
      <div style="color:var(--text-muted);font-family:var(--editor-font);font-size:10.5px;word-break:break-word">${summary}${more}</div>
    `;
  }

  async function syncExternalPackages({ upgradeLatest = true, packages = null, silent = false } = {}) {
    if (state.pkgSyncing) return;
    state.pkgSyncing = true;
    renderPkgSyncBanner();
    try {
      const payload = {
        upgradeLatest: Boolean(upgradeLatest),
        unsaved: collectUnsavedMap(),
      };
      if (Array.isArray(packages) && packages.length > 0) {
        payload.packages = packages;
      }
      const res = await api("/api/packages/sync", { body: payload });
      const synced = res.sync?.packages || [];
      if (synced.length > 0) {
        state.syncedPackages = synced;
      }
      if (res.config) state.config = res.config;
      if (res.tree) state.tree = res.tree;
      if (res.diagnostics) state.diagnostics = res.diagnostics;
      if (res.targetSummary) state.targetSummary = res.targetSummary;
      if (res.symbolsByModule) state.symbolsByModule = res.symbolsByModule;

      // Refresh catalog metadata so latest synced version numbers appear immediately
      await loadPackageCatalog().catch(() => {});
      renderFileTree();
      renderDiagnostics();
      if ($("panel-outline")?.classList.contains("active")) renderOutlineAndCompat();
      renderEditorLayer();
      const cur = getActiveTab();
      if (cur && cur.kind === "package") {
        renderPackageDetailView(cur.pkgName);
      }
      triggerLiveAnalyze();

      if (res.sync?.logs && !silent) {
        const outEl = $("outputConsole");
        if (outEl) {
          outEl.textContent += `\n=== Hex External Libraries Sync (${upgradeLatest ? "Latest Upgrade" : "Cache/Lockfile"}) ===\n${res.sync.logs}`;
          outEl.scrollTop = outEl.scrollHeight;
        }
      }
      if (!silent) {
        if (synced.length > 0) {
          toast(`✓ ${synced.length} 個の外部ライブラリ (${synced.map((p) => p.name + " v" + p.version).slice(0, 3).join(", ")}) の最新文法・定義を適応しました`);
        } else {
          toast("外部ライブラリの同期チェックが完了しました");
        }
      }
    } catch (err) {
      if (!silent) {
        toast("外部ライブラリ同期エラー: " + err.message);
      }
    } finally {
      state.pkgSyncing = false;
      renderPkgSyncBanner();
    }
  }

  function scheduleAutoHexSyncIfMissing() {
    setTimeout(() => {
      const deps = Object.keys(state.config?.dependencies || {});
      const devDeps = Object.keys(state.config?.devDependencies || {});
      if (deps.length > 0 || devDeps.length > 0) {
        syncExternalPackages({ upgradeLatest: false, silent: true });
      }
    }, 350);
  }

  // ==================== GLEAM REPL & INTEGRATED TERMINAL ====================
  async function evalRepl() {
    const inputEl = $("replInput");
    const code = inputEl.value.trim();
    if (!code) return;
    state.replCmdHistory.push(code);
    state.replHistIdx = state.replCmdHistory.length;
    inputEl.value = "";

    const res = await api("/api/repl/eval", {
      body: { input: code, target: state.config.target, unsaved: collectUnsavedMap() },
    });

    const entry = document.createElement("div");
    entry.className = "repl-entry";
    if (res.error) {
      entry.innerHTML = `<div class="repl-in">gleam&gt; ${escapeHTML(code)}</div><div class="repl-err">Error: ${escapeHTML(res.error)}</div>`;
    } else {
      entry.innerHTML = `
        <div class="repl-in">gleam&gt; ${escapeHTML(code)}</div>
        ${res.stdout ? `<div>${escapeHTML(res.stdout.trimEnd())}</div>` : ""}
        <div><span class="repl-val">${escapeHTML(res.value)}</span> <span class="repl-type">: ${escapeHTML(res.type)}</span></div>
        ${res.compiledPreview ? `<div class="repl-compiled">// [${res.target}] ${escapeHTML(res.compiledPreview.split("\n").slice(0, 4).join(" "))}</div>` : ""}
      `;
    }
    const hist = $("replHistory");
    hist.appendChild(entry);
    hist.scrollTop = hist.scrollHeight;
  }

  async function execTerminal() {
    const inputEl = $("termInput");
    const cmd = inputEl.value.trim();
    if (!cmd) return;
    state.termCmdHistory.push(cmd);
    state.termHistIdx = state.termCmdHistory.length;
    inputEl.value = "";

    const hist = $("termHistory");
    hist.textContent += `PS> ${cmd}\n`;
    try {
      const res = await api("/api/terminal/exec", { body: { command: cmd } });
      if (res.stdout) hist.textContent += res.stdout + (res.stdout.endsWith("\n") ? "" : "\n");
      if (res.stderr) hist.textContent += res.stderr + (res.stderr.endsWith("\n") ? "" : "\n");
      if (res.cwd) {
        const leaf = res.cwd.split(/[\\/]/).pop();
        $("termCwdLabel").textContent = `PS ${leaf}>`;
      }
      hist.scrollTop = hist.scrollHeight;
      // Sync open src tabs & file tree in case terminal command modified workspace files (e.g. gleam format / git)
      await reloadWorkspaceAndOpenTabsFromDisk();
    } catch (err) {
      hist.textContent += `Error: ${err.message}\n`;
    }
  }

  // ==================== COMMAND PALETTE, VS CODE MENU ENGINE & WORKSPACE BROWSER ====================
  function hasActiveCodeEditor() {
    const cur = getActiveTab();
    return Boolean(cur && isTabUsingCodeEditor(cur));
  }

  function editorUndo() {
    if (!hasActiveCodeEditor()) return;
    textarea.focus();
    document.execCommand("undo");
    syncEditorMutation();
  }

  function editorRedo() {
    if (!hasActiveCodeEditor()) return;
    textarea.focus();
    document.execCommand("redo");
    syncEditorMutation();
  }

  async function editorCut() {
    if (!hasActiveCodeEditor()) return;
    textarea.focus();
    let s = textarea.selectionStart;
    let e = textarea.selectionEnd;
    const val = textarea.value;
    if (s === e) {
      const lineStart = val.lastIndexOf("\n", s - 1) + 1;
      let lineEnd = val.indexOf("\n", s);
      if (lineEnd < 0) lineEnd = val.length;
      else lineEnd += 1;
      s = lineStart;
      e = lineEnd;
    }
    const text = val.slice(s, e);
    try {
      await navigator.clipboard.writeText(text);
    } catch (_) {}
    textarea.value = val.slice(0, s) + val.slice(e);
    textarea.setSelectionRange(s, s);
    syncEditorMutation();
  }

  async function editorCopy() {
    if (!hasActiveCodeEditor()) return;
    let s = textarea.selectionStart;
    let e = textarea.selectionEnd;
    const val = textarea.value;
    if (s === e) {
      const lineStart = val.lastIndexOf("\n", s - 1) + 1;
      let lineEnd = val.indexOf("\n", s);
      if (lineEnd < 0) lineEnd = val.length;
      else lineEnd += 1;
      s = lineStart;
      e = lineEnd;
    }
    const text = val.slice(s, e);
    if (text) {
      try {
        await navigator.clipboard.writeText(text);
        toast("クリップボードにコピーしました");
      } catch (_) {}
    }
  }

  async function editorPaste() {
    if (!hasActiveCodeEditor()) return;
    try {
      const clip = await navigator.clipboard.readText();
      if (!clip) return;
      textarea.focus();
      const s = textarea.selectionStart;
      const e = textarea.selectionEnd;
      textarea.value = textarea.value.slice(0, s) + clip + textarea.value.slice(e);
      const caret = s + clip.length;
      textarea.setSelectionRange(caret, caret);
      syncEditorMutation();
    } catch (_) {
      textarea.focus();
      document.execCommand("paste");
    }
  }

  function toggleBlockComment() {
    if (!hasActiveCodeEditor()) return;
    const ext = currentFileExt(state.activePath).toLowerCase();
    if (ext === ".gleam" || ext === ".toml" || ext === ".erl") {
      toggleLineComment();
      return;
    }
    const val = textarea.value;
    const s = textarea.selectionStart;
    const e = textarea.selectionEnd;
    const sel = val.slice(s, e);
    if (sel.startsWith("/*") && sel.endsWith("*/")) {
      const unwrapped = sel.slice(2, -2);
      textarea.value = val.slice(0, s) + unwrapped + val.slice(e);
      textarea.setSelectionRange(s, s + unwrapped.length);
    } else {
      const wrapped = `/* ${sel} */`;
      textarea.value = val.slice(0, s) + wrapped + val.slice(e);
      textarea.setSelectionRange(s, s + wrapped.length);
    }
    syncEditorMutation();
  }

  function editorSelectAll() {
    if (!hasActiveCodeEditor()) return;
    textarea.focus();
    textarea.setSelectionRange(0, textarea.value.length);
    updateCursorStatus();
  }

  function editorSelectLine() {
    if (!hasActiveCodeEditor()) return;
    const val = textarea.value;
    const pos = textarea.selectionStart;
    const lineStart = val.lastIndexOf("\n", pos - 1) + 1;
    let lineEnd = val.indexOf("\n", textarea.selectionEnd);
    if (lineEnd < 0) lineEnd = val.length;
    else lineEnd += 1;
    textarea.focus();
    textarea.setSelectionRange(lineStart, lineEnd);
    updateCursorStatus();
  }

  function editorSelectWord() {
    if (!hasActiveCodeEditor()) return;
    const val = textarea.value;
    let s = textarea.selectionStart;
    let e = textarea.selectionEnd;
    if (s === e) {
      while (s > 0 && /[A-Za-z0-9_]/.test(val[s - 1])) s--;
      while (e < val.length && /[A-Za-z0-9_]/.test(val[e])) e++;
      textarea.focus();
      textarea.setSelectionRange(s, e);
    } else {
      const needle = val.slice(s, e);
      let nextPos = val.indexOf(needle, e);
      if (nextPos < 0) nextPos = val.indexOf(needle, 0);
      if (nextPos >= 0) {
        textarea.focus();
        textarea.setSelectionRange(nextPos, nextPos + needle.length);
      }
    }
    updateCursorStatus();
    updateActiveEditorLineFast();
  }

  function getSelectedLineRange() {
    const lines = textarea.value.split("\n");
    const sPos = textarea.selectionStart;
    let ePos = textarea.selectionEnd;
    if (ePos > sPos && textarea.value[ePos - 1] === "\n") ePos--;
    const startLineIdx = textarea.value.slice(0, sPos).split("\n").length - 1;
    const endLineIdx = textarea.value.slice(0, ePos).split("\n").length - 1;
    return { lines, startLineIdx, endLineIdx };
  }

  function lineIdxToOffset(lines, idx) {
    let off = 0;
    for (let i = 0; i < idx; i++) off += lines[i].length + 1;
    return off;
  }

  function editorMoveLine(dir) {
    if (!hasActiveCodeEditor()) return;
    const { lines, startLineIdx, endLineIdx } = getSelectedLineRange();
    if (dir < 0 && startLineIdx === 0) return;
    if (dir > 0 && endLineIdx >= lines.length - 1) return;

    const count = endLineIdx - startLineIdx + 1;
    const block = lines.splice(startLineIdx, count);
    const insertAt = startLineIdx + dir;
    lines.splice(insertAt, 0, ...block);

    textarea.value = lines.join("\n");
    const newStart = lineIdxToOffset(lines, insertAt);
    const newEnd = newStart + block.join("\n").length;
    textarea.focus();
    textarea.setSelectionRange(newStart, newEnd);
    syncEditorMutation();
  }

  function editorCopyLine(dir) {
    if (!hasActiveCodeEditor()) return;
    const { lines, startLineIdx, endLineIdx } = getSelectedLineRange();
    const block = lines.slice(startLineIdx, endLineIdx + 1);
    const insertAt = dir < 0 ? startLineIdx : endLineIdx + 1;
    lines.splice(insertAt, 0, ...block);

    textarea.value = lines.join("\n");
    const targetIdx = dir < 0 ? startLineIdx : endLineIdx + 1;
    const newStart = lineIdxToOffset(lines, targetIdx);
    const newEnd = newStart + block.join("\n").length;
    textarea.focus();
    textarea.setSelectionRange(newStart, newEnd);
    syncEditorMutation();
  }

  function editorDeleteLine() {
    if (!hasActiveCodeEditor()) return;
    const { lines, startLineIdx, endLineIdx } = getSelectedLineRange();
    lines.splice(startLineIdx, endLineIdx - startLineIdx + 1);
    if (lines.length === 0) lines.push("");
    const nextIdx = Math.min(startLineIdx, lines.length - 1);
    textarea.value = lines.join("\n");
    const caret = lineIdxToOffset(lines, nextIdx);
    textarea.focus();
    textarea.setSelectionRange(caret, caret);
    syncEditorMutation();
  }

  function editorIndentLines(outdent = false) {
    if (!hasActiveCodeEditor()) return;
    const { lines, startLineIdx, endLineIdx } = getSelectedLineRange();
    for (let i = startLineIdx; i <= endLineIdx; i++) {
      lines[i] = outdent ? lines[i].replace(/^ {1,2}/, "") : "  " + lines[i];
    }
    textarea.value = lines.join("\n");
    const newStart = lineIdxToOffset(lines, startLineIdx);
    const newEnd = lineIdxToOffset(lines, endLineIdx) + lines[endLineIdx].length;
    textarea.focus();
    textarea.setSelectionRange(newStart, newEnd);
    syncEditorMutation();
  }

  async function saveActiveFileAs() {
    const cur = getActiveTab();
    if (!cur || cur.kind === "package" || cur.kind === "git") return;
    const dest = await askInputModal({
      title: "名前を付けて保存 (Save As)",
      label: "保存先のワークスペース内相対パス:",
      defaultValue: cur.path,
    });
    if (!dest) return;
    try {
      const res = await api("/api/files/write", { body: { path: dest, content: cur.content || "" } });
      state.tree = res.tree;
      if (res.git) state.git = res.git;
      renderFileTree();
      renderGitPanel();
      await openFile(res.path);
      toast(`名前を付けて保存しました: ${res.path}`);
    } catch (err) {
      toast("保存失敗: " + err.message);
    }
  }

  async function revertActiveFileFromDisk() {
    const cur = getActiveTab();
    if (!cur || cur.kind === "package" || cur.kind === "git") return;
    if (isTabDirty(cur)) {
      const ok = await askConfirmModal({
        title: "ファイルの再読み込み (Revert File)",
        message: `'${cur.path}' の未保存の編集内容を破棄し、ディスク上の状態に戻しますか？`,
        okLabel: "再読み込み",
        danger: true,
      });
      if (!ok) return;
    }
    try {
      const res = await api(`/api/files/read?path=${encodeURIComponent(cur.path)}`);
      const contentStr = typeof res.content === "string" ? res.content : "";
      cur.content = contentStr;
      cur.savedContent = contentStr;
      if (isTabUsingCodeEditor(cur)) {
        applyActiveBufferUpdate(contentStr, { markSaved: true });
      }
      renderTabs();
      toast(`ディスクから再読み込みしました: ${cur.path}`);
    } catch (err) {
      toast("再読み込み失敗: " + err.message);
    }
  }

  function closeActiveTab() {
    if (state.splitOpen && state.focusedEditorGroup === "right" && state.secondaryPath) {
      closeRightTab(state.secondaryPath);
      return;
    }
    if (state.activePath) closeTab(state.activePath);
  }

  async function closeAllTabs() {
    await closeAllTabsInGroup("left");
    if (state.rightTabs.length > 0) {
      await closeAllTabsInGroup("right");
    }
  }

  function cycleOpenTabs(delta = 1) {
    if (state.tabs.length <= 1) return;
    const idx = state.tabs.findIndex((t) => t.path === state.activePath);
    const nextIdx = ((idx < 0 ? 0 : idx) + delta + state.tabs.length) % state.tabs.length;
    const next = state.tabs[nextIdx];
    if (!next) return;
    if (next.kind === "package") openPackageDetail(next.pkgName);
    else if (next.kind === "git") openGitCenter();
    else openFile(next.path);
  }

  function copyActiveFilePath(relative = false) {
    const rel = getActiveOrLastFilePath();
    if (!rel) {
      if (state.workspaceDir) {
        navigator.clipboard?.writeText(state.workspaceDir);
        toast(`ワークスペースパスをコピーしました: ${state.workspaceDir}`);
      }
      return;
    }
    const text = relative
      ? rel
      : `${(state.workspaceDir || "").replace(/[\\/]+$/, "")}\\${rel.replace(/\//g, "\\")}`;
    navigator.clipboard?.writeText(text);
    toast(`パスをコピーしました: ${text}`);
  }

  async function openDefinitionToSide() {
    if (!hasActiveCodeEditor()) return;
    const { line, col } = getCursorLineCol();
    try {
      const res = await api("/api/intel/definition", {
        body: { file: state.activePath, line, col, unsaved: collectUnsavedMap() },
      });
      if (!res.location) {
        toast("定義が見つかりません");
        return;
      }
      await openInSecondarySplit(res.location.file);
      toast(`分割ペインに定義を開きました: ${res.location.file}:${res.location.span.start.line}`);
    } catch (err) {
      toast("定義検索エラー: " + err.message);
    }
  }

  async function jumpToDiagnostic(delta = 1) {
    const diags = getAllDiagnostics();
    if (diags.length === 0) {
      toast("現在エラーや警告はありません");
      return;
    }
    const curLoc = getCursorLineCol();
    let idx = diags.findIndex(
      (d) => d.file === state.activePath && (d.span?.start?.line || 1) === curLoc.line
    );
    if (idx < 0) {
      idx = delta > 0 ? 0 : diags.length - 1;
    } else {
      idx = (idx + delta + diags.length) % diags.length;
    }
    const target = diags[idx];
    await openFile(target.file, target.span?.start?.line || 1, target.span?.start?.column || 1);
  }

  function toggleCurrentLineBreakpoint() {
    if (!hasActiveCodeEditor() || !state.activePath) return;
    const { line } = getCursorLineCol();
    toggleBreakpoint(state.activePath, line);
  }

  async function clearAllBreakpoints() {
    state.breakpoints = {};
    await api("/api/debug/breakpoints", { body: { breakpoints: {} } }).catch(() => {});
    renderEditorLayer();
    toast("すべてのブレークポイントを解除しました");
  }

  function toggleLeftSidebar() {
    const sidebar = $("leftSidebar");
    const collapsed = sidebar.classList.toggle("collapsed");
    if (collapsed) {
      document.querySelectorAll(".act-btn").forEach((b) => b.classList.remove("active"));
    } else {
      state.editorAreaMaximized = false;
      const activePanel = document.querySelector(".side-panel.active")?.id?.replace(/^panel-/, "") || "explorer";
      document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === activePanel));
    }
    syncLayoutButtonsUI();
    renderTabs();
  }

  function toggleBottomPanel() {
    const hidden = $("bottomPanel").classList.toggle("hidden");
    if (!hidden) state.editorAreaMaximized = false;
    syncLayoutButtonsUI();
    renderTabs();
  }

  function toggleActionToolbar() {
    state.showActionToolbar = !state.showActionToolbar;
    localStorage.setItem("gleam_ide_action_tb", state.showActionToolbar ? "1" : "0");
    syncLayoutButtonsUI();
  }

  function toggleStatusBar() {
    state.showStatusBar = !state.showStatusBar;
    localStorage.setItem("gleam_ide_statusbar", state.showStatusBar ? "1" : "0");
    syncLayoutButtonsUI();
  }

  function toggleZenMode() {
    const left = $("leftSidebar");
    const leftRes = $("leftSidebarResizer");
    const right = $("inspectorPane");
    const rightRes = $("rightInspectorResizer");
    const bottom = $("bottomPanel");
    const bottomRes = $("bottomPanelResizer");
    const actBar = document.querySelector(".activity-bar");

    if (!state.zenMode) {
      state.prevZenState = {
        leftCollapsed: left.classList.contains("collapsed"),
        rightHidden: right.classList.contains("hidden"),
        bottomHidden: bottom.classList.contains("hidden"),
        actionTb: state.showActionToolbar,
        statusBar: state.showStatusBar,
      };
      left.classList.add("collapsed");
      leftRes.classList.add("hidden");
      right.classList.add("hidden");
      rightRes.classList.add("hidden");
      bottom.classList.add("hidden");
      bottomRes.classList.add("hidden");
      actBar?.classList.add("hidden");
      state.showActionToolbar = false;
      state.zenMode = true;
      toast("Zen Mode (集中モード) を有効にしました (Ctrl+K Z または 表示 > 外観を開く > Zen Mode で解除)");
    } else {
      const p = state.prevZenState || {};
      actBar?.classList.remove("hidden");
      if (!p.leftCollapsed) {
        left.classList.remove("collapsed");
        leftRes.classList.remove("hidden");
      }
      if (!p.rightHidden) {
        right.classList.remove("hidden");
        rightRes.classList.remove("hidden");
      }
      if (!p.bottomHidden) {
        bottom.classList.remove("hidden");
        bottomRes.classList.remove("hidden");
      }
      state.showActionToolbar = p.actionTb !== false;
      state.showStatusBar = p.statusBar !== false;
      state.zenMode = false;
    }
    syncLayoutButtonsUI();
  }

  function persistSettingsQuick() {
    applySettingsToDOM();
    renderEditorLayer();
    api("/api/settings", { body: state.settings }).catch(() => {});
  }

  function toggleAutoSaveSetting() {
    state.settings.autoSave = !state.settings.autoSave;
    persistSettingsQuick();
    toast(state.settings.autoSave ? "自動保存 (Auto Save) を有効にしました" : "自動保存 (Auto Save) を無効にしました");
  }

  function toggleWordWrapSetting() {
    state.settings.wordWrap = !state.settings.wordWrap;
    persistSettingsQuick();
    toast(state.settings.wordWrap ? "行の折り返し (Word Wrap) を有効にしました" : "行の折り返し (Word Wrap) を無効にしました");
  }

  function toggleMinimapSetting() {
    state.settings.minimap = !state.settings.minimap;
    persistSettingsQuick();
  }

  function setColorTheme(themeId) {
    state.settings.theme = themeId;
    persistSettingsQuick();
  }

  function adjustEditorZoom(delta) {
    if (delta === 0) state.settings.fontSize = 14;
    else state.settings.fontSize = Math.max(11, Math.min(24, (state.settings.fontSize || 14) + delta));
    persistSettingsQuick();
    toast(`エディタ文字サイズ: ${state.settings.fontSize}px`);
  }

  function openNewProjectModal() {
    const parentInp = $("newProjParent");
    if (parentInp) {
      parentInp.value = state.ideBaseDir || "";
    }
    $("newProjectModal").classList.remove("hidden");
    $("newProjName")?.focus();
    $("newProjName")?.select();
  }

  // Visual In-IDE Directory Browser Modal (always starts at state.ideBaseDir unless startDir specified!)
  function openInIdeDirectoryPicker({
    title = "📂 フォルダーを開く (IDE格納場所から選択)",
    buttonLabel = "このフォルダーを開く",
    startDir = "",
  } = {}) {
    return new Promise((resolve) => {
      const overlay = $("folderBrowserModal");
      const listEl = $("fbDirList");
      const pathInp = $("fbPathInput");
      const metaEl = $("fbCurrentMeta");
      const hintEl = $("fbSelectedHint");
      const driveBar = $("fbDriveBar");
      $("fbModalTitle").textContent = title;
      $("fbOpenBtn").textContent = buttonLabel;
      overlay.classList.remove("hidden");

      let currentDir = "";
      let parentDir = "";
      let ideHomeDir = state.ideBaseDir || "";
      let selectedDir = "";

      const updateSelection = (dirPath) => {
        selectedDir = dirPath;
        hintEl.textContent = dirPath ? `選択中: ${dirPath}` : "";
        listEl.querySelectorAll(".fb-dir-row").forEach((r) => {
          r.classList.toggle("selected", r.dataset.dirPath === dirPath);
        });
      };

      const loadDir = async (dirPath = "", mkdirName = "") => {
        try {
          const res = await api("/api/workspace/browse", {
            body: { path: dirPath || ideHomeDir || "", mkdir: mkdirName },
          });
          currentDir = res.currentDir || "";
          parentDir = res.parentDir || "";
          if (res.ideBaseDir) {
            ideHomeDir = res.ideBaseDir;
            state.ideBaseDir = res.ideBaseDir;
          }
          pathInp.value = currentDir;
          $("fbBtnParent").disabled = !parentDir;
          updateSelection(currentDir);

          const isIdeDir = ideHomeDir && currentDir.toLowerCase() === ideHomeDir.toLowerCase();
          const badges = [];
          if (isIdeDir) badges.push('<span class="sfv-pill safe">🏠 IDE格納ディレクトリ</span>');
          if (res.hasGleamToml) badges.push('<span class="sfv-pill safe">✦ gleam.toml あり</span>');
          if (res.hasGit) badges.push('<span class="sfv-pill">🌿 Git リポジトリ</span>');
          metaEl.innerHTML = `
            <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">現在表示中: <strong style="color:var(--text-main);font-family:var(--editor-font)">${escapeHTML(currentDir)}</strong></span>
            <span style="display:flex;gap:4px;flex-shrink:0">${badges.join("")}</span>
          `;

          driveBar.innerHTML = (res.roots || [])
            .map((dr) => `<button class="mini-btn" data-drive="${escapeHTML(dr)}" title="${escapeHTML(dr)} ドライブへ移動">${escapeHTML(dr)}</button>`)
            .join("");
          driveBar.querySelectorAll("[data-drive]").forEach((b) => {
            b.onclick = () => loadDir(b.dataset.drive);
          });

          listEl.innerHTML = "";
          if (parentDir) {
            const upRow = document.createElement("div");
            upRow.className = "fb-dir-row";
            upRow.innerHTML = `<span>⬆ .. (親ディレクトリへ移動)</span><span style="color:var(--text-dim);font-size:11px">${escapeHTML(parentDir)}</span>`;
            upRow.onclick = () => loadDir(parentDir);
            listEl.appendChild(upRow);
          }

          const dirs = res.directories || [];
          if (dirs.length === 0) {
            const empty = document.createElement("div");
            empty.style.cssText = "padding:14px;color:var(--text-dim);font-size:12px";
            empty.textContent = "(サブフォルダーはありません — 下のボタンでこのフォルダー自体を選択できます)";
            listEl.appendChild(empty);
          }

          for (const d of dirs) {
            const row = document.createElement("div");
            row.className = "fb-dir-row";
            row.dataset.dirPath = d.path;
            const tags = [];
            if (d.hasGleamToml) tags.push('<span class="json-badge-ok" style="font-size:10.5px;padding:1px 6px">✦ Gleam Project</span>');
            if (d.hasGit) tags.push('<span class="sfv-pill" style="font-size:10.5px">🌿 Git</span>');
            row.innerHTML = `
              <div style="display:flex;align-items:center;gap:7px;min-width:0;flex:1">
                <span>${d.hasGleamToml ? "📂" : "📁"}</span>
                <span style="font-weight:${d.hasGleamToml ? "600" : "400"};overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${escapeHTML(d.name)}</span>
              </div>
              <div style="display:flex;align-items:center;gap:5px;flex-shrink:0">
                ${tags.join("")}
                <button class="mini-btn fb-enter-btn" title="このフォルダーの中を開く">中へ ▸</button>
              </div>
            `;
            row.onclick = (e) => {
              if (e.target.closest(".fb-enter-btn")) {
                loadDir(d.path);
                return;
              }
              updateSelection(d.path);
            };
            row.ondblclick = () => {
              if (d.hasGleamToml) {
                finish(d.path);
              } else {
                loadDir(d.path);
              }
            };
            listEl.appendChild(row);
          }
        } catch (err) {
          toast("ディレクトリ参照エラー: " + err.message);
        }
      };

      const finish = (chosenPath) => {
        overlay.classList.add("hidden");
        $("fbOpenBtn").onclick = null;
        $("fbCancelBtn").onclick = null;
        $("fbCloseBtn").onclick = null;
        $("fbBtnIdeHome").onclick = null;
        $("fbBtnParent").onclick = null;
        $("fbBtnGoPath").onclick = null;
        $("fbBtnNewFolder").onclick = null;
        $("fbBtnNativeDialog").onclick = null;
        pathInp.onkeydown = null;
        resolve(chosenPath || "");
      };

      $("fbOpenBtn").onclick = () => finish(selectedDir || currentDir);
      $("fbCancelBtn").onclick = () => finish("");
      $("fbCloseBtn").onclick = () => finish("");
      $("fbBtnIdeHome").onclick = () => loadDir(ideHomeDir);
      $("fbBtnParent").onclick = () => { if (parentDir) loadDir(parentDir); };
      $("fbBtnGoPath").onclick = () => loadDir(pathInp.value.trim());
      pathInp.onkeydown = (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          loadDir(pathInp.value.trim());
        } else if (e.key === "Escape") {
          e.preventDefault();
          finish("");
        }
      };
      $("fbBtnNewFolder").onclick = async () => {
        const name = await askInputModal({
          title: "新規フォルダーの作成",
          label: `${currentDir} 内に作成するフォルダー名:`,
          defaultValue: "new_project",
        });
        if (name) loadDir(currentDir, name);
      };
      $("fbBtnNativeDialog").onclick = async () => {
        try {
          const pick = await api("/api/desktop/pick-folder", { body: { startDir: currentDir || ideHomeDir } });
          if (pick.supported && !pick.cancelled && pick.path) {
            finish(pick.path);
          } else if (!pick.supported) {
            toast("現在のモードではIDE内フォルダーブラウザを使用中です");
          }
        } catch (err) {
          toast("ダイアログ起動失敗: " + err.message);
        }
      };

      loadDir(startDir || state.ideBaseDir || "");
    });
  }

  async function openWorkspaceDirectory(targetPath) {
    if (!targetPath) return;
    try {
      const data = await api("/api/workspace/open", { body: { path: targetPath } });
      state.tabs = [];
      state.rightTabs = [];
      state.closedTabsHistory = [];
      state.activePath = "";
      state.secondaryPath = "";
      state.splitOpen = false;
      state.clientDiagnostics = {};
      state.gitLogCommits = null;
      state.gitSelectedHash = "";
      state.gitCommitDetail = null;
      state.navHistory = [];
      state.navIndex = -1;
      updateNavButtonsUI();
      applyFullState(data);
      if (data.defaultFile) {
        await openFile(data.defaultFile);
      } else {
        updateWorkspaceSurface(null);
        textarea.value = "";
        renderTabs();
        renderEditorLayer();
      }
      toast(`フォルダーを開きました: ${data.workspaceDir}`);
      scheduleAutoHexSyncIfMissing();
    } catch (err) {
      toast("フォルダーを開けませんでした: " + err.message);
    }
  }

  function openKeyboardShortcutsModal() {
    const overlay = $("shortcutsModal");
    const filterInp = $("shortcutsFilterInput");
    const wrap = $("shortcutsTableWrap");
    overlay.classList.remove("hidden");
    filterInp.value = "";

    const extraShortcuts = [
      { label: "Edit: インデント追加 / 削除", kb: "Tab / Shift+Tab" },
      { label: "IntelliSense: コード補完を表示", kb: "Ctrl+Space" },
      { label: "Editor: Ctrl+クリックで定義へ移動", kb: "Ctrl+Click" },
    ];

    const renderTable = (q) => {
      const needle = (q || "").toLowerCase().trim();
      const rows = [...COMMANDS.filter((c) => c.kb), ...extraShortcuts].filter(
        (r) => !needle || r.label.toLowerCase().includes(needle) || (r.kb || "").toLowerCase().includes(needle)
      );
      wrap.innerHTML = `
        <table class="shortcuts-table">
          <thead>
            <tr>
              <th>コマンド</th>
              <th style="width:190px">キーバインド</th>
            </tr>
          </thead>
          <tbody>
            ${rows.map((r) => `
              <tr>
                <td>${escapeHTML(r.label)}</td>
                <td><kbd style="background:var(--bg-panel);border:1px solid var(--border-strong);padding:2px 7px;border-radius:4px;font-family:var(--editor-font);font-size:11.5px">${escapeHTML(r.kb)}</kbd></td>
              </tr>
            `).join("")}
          </tbody>
        </table>
      `;
    };

    filterInp.oninput = () => renderTable(filterInp.value);
    renderTable("");
    requestAnimationFrame(() => filterInp.focus());
  }

  function openInfoModal(mode = "about") {
    const overlay = $("infoModal");
    const titleEl = $("infoModalTitle");
    const bodyEl = $("infoModalBody");
    const copyBtn = $("btnCopyInfoModal");
    overlay.classList.remove("hidden");

    const t = state.toolchain || {};
    const diagText = [
      `Gleam Studio IDE — Dual-Target Native Desktop Environment`,
      `IDE 格納ディレクトリ : ${state.ideBaseDir || "(未取得)"}`,
      `現在のワークスペース : ${state.workspaceDir || "(未取得)"}`,
      `現在のターゲット     : ${state.config.target === "javascript" ? `JavaScript Mode (${state.config.jsRuntime || "nodejs"})` : "BEAM Mode (Erlang/OTP)"}`,
      `内蔵エンジン         : ${t.builtinEngine || "Gleam Studio Native Go Engine"}`,
      `Gleam CLI            : ${t.gleamVersion || "(未検出 — 内蔵Goエンジンで完全動作)"}`,
      `Erlang / OTP         : ${t.erlangVersion ? `OTP ${t.erlangVersion} (${t.erlangCli || "erl"})` : "(未検出 — 内蔵BEAMアクターVMで動作)"}`,
      `Node.js              : ${t.nodeVersion ? `${t.nodeVersion} (${t.nodeCli || "node"})` : "(未検出)"}`,
      `Git                  : ${t.gitVersion || state.git?.gitVersion || "(未検出)"}`,
    ].join("\n");

    copyBtn.onclick = () => {
      navigator.clipboard?.writeText(diagText);
      toast("環境・診断情報をクリップボードにコピーしました");
    };

    if (mode === "welcome") {
      titleEl.textContent = "✦ Gleam Studio IDE へようこそ";
      bodyEl.innerHTML = `
        <div style="display:flex;flex-direction:column;gap:12px;font-size:12.5px;line-height:1.6">
          <p><strong>Gleam Studio IDE</strong> は、<strong>BEAM (Erlang/OTP) モード</strong> と <strong>JavaScript (ESM) モード</strong> をワンクリックで切り替えながら開発・デバッグ・テスト・Git管理を行える高速デスクトップ IDE です。</p>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:8px">
            <button class="fmb-btn primary" id="welBtnOpenFolder" style="padding:10px;justify-content:center">📂 フォルダーを開く (IDE格納場所から)</button>
            <button class="fmb-btn" id="welBtnNewProj" style="padding:10px;justify-content:center">✦ 新規 Gleam プロジェクト作成</button>
            <button class="fmb-btn" id="welBtnGitGraph" style="padding:10px;justify-content:center">🌿 Git ソース管理グラフを開く</button>
            <button class="fmb-btn" id="welBtnShortcuts" style="padding:10px;justify-content:center">⌨ キーボード ショートカット一覧</button>
          </div>
          <div class="pe-kv-box">
            <span class="pe-kv-label">🏠 IDE 格納ディレクトリ (フォルダー選択の開始場所)</span>
            <span class="pe-kv-val" style="font-family:var(--editor-font)">${escapeHTML(state.ideBaseDir || "-")}</span>
          </div>
          <div class="pe-kv-box">
            <span class="pe-kv-label">📂 現在開いているワークスペース</span>
            <span class="pe-kv-val" style="font-family:var(--editor-font)">${escapeHTML(state.workspaceDir || "-")}</span>
          </div>
        </div>
      `;
      $("welBtnOpenFolder").onclick = () => { overlay.classList.add("hidden"); promptOpenWorkspace(); };
      $("welBtnNewProj").onclick = () => { overlay.classList.add("hidden"); openNewProjectModal(); };
      $("welBtnGitGraph").onclick = () => { overlay.classList.add("hidden"); openGitCenter("history"); };
      $("welBtnShortcuts").onclick = () => { overlay.classList.add("hidden"); openKeyboardShortcutsModal(); };
      return;
    }

    titleEl.textContent = mode === "diagnostics" ? "🩺 ツールチェーン & ランタイム環境診断" : "✦ Gleam Studio IDE バージョン情報";
    bodyEl.innerHTML = `
      <div style="display:flex;align-items:center;gap:12px;margin-bottom:4px">
        <img src="/icon.svg" width="42" height="42" style="border-radius:8px" alt="Gleam Studio" />
        <div>
          <div style="font-size:15px;font-weight:700;color:var(--text-main)">Gleam Studio IDE</div>
          <div style="font-size:12px;color:var(--text-muted)">High-Performance Dual-Target (BEAM &amp; JavaScript) Native Desktop IDE</div>
        </div>
      </div>
      <pre style="padding:12px;background:var(--bg-editor);border:1px solid var(--border-strong);border-radius:6px;font-family:var(--editor-font);font-size:12px;line-height:1.65;white-space:pre-wrap;user-select:text">${escapeHTML(diagText)}</pre>
    `;
  }

  const COMMANDS = [
    { id: "target.toggle", label: "Target: JavaScript Mode ⇄ BEAM Mode を切り替え", kb: "Alt+T", run: () => switchTargetMode(state.config.target === "javascript" ? "erlang" : "javascript") },
    { id: "target.js", label: "Target: JavaScript (ES Modules) モードへ切替", run: () => switchTargetMode("javascript") },
    { id: "target.beam", label: "Target: BEAM (Erlang/OTP) モードへ切替", run: () => switchTargetMode("erlang") },
    { id: "file.new", label: "File: 新しいテキスト ファイル", kb: "Ctrl+N", run: () => promptNewFile("src/") },
    { id: "project.new", label: "File: 新しい Gleam プロジェクト作成...", kb: "Ctrl+Alt+N", run: () => openNewProjectModal() },
    { id: "folder.new", label: "File: 新しいフォルダー作成...", run: () => promptNewFolder("src/") },
    { id: "quickopen.open", label: "File: ファイルを開く / ファイルへ移動...", kb: "Ctrl+P", run: () => openPalette("files") },
    { id: "workspace.open", label: "File: フォルダーを開く (IDE格納場所から選択)...", kb: "Ctrl+O", run: () => promptOpenWorkspace() },
    { id: "workspace.browse", label: "File: IDE内フォルダーブラウザで開く (IDE格納場所基準)...", kb: "Ctrl+K Ctrl+O", run: () => promptOpenWorkspace({ useInIdeBrowser: true }) },
    { id: "file.save", label: "File: 保存", kb: "Ctrl+S", run: () => saveActiveFile() },
    { id: "file.saveAs", label: "File: 名前を付けて保存...", kb: "Ctrl+Shift+Alt+S", run: () => saveActiveFileAs() },
    { id: "file.saveAll", label: "File: すべて保存", kb: "Ctrl+Shift+S", run: () => saveAllFiles() },
    { id: "file.autoSave", label: "File: 自動保存 (Auto Save) の切り替え", run: () => toggleAutoSaveSetting() },
    { id: "file.revert", label: "File: ファイルをディスクから再読み込み", run: () => revertActiveFileFromDisk() },
    { id: "file.close", label: "File: エディターを閉じる", kb: "Ctrl+W", run: () => closeActiveTab() },
    { id: "file.closeSaved", label: "File: 保存したものを閉じる (Close Saved)", kb: "Ctrl+K U", run: () => closeSavedTabs() },
    { id: "file.closeAll", label: "File: すべてのエディターを閉じる", kb: "Ctrl+K Ctrl+W", run: () => closeAllTabs() },
    { id: "file.reopenClosed", label: "View: 閉じたタブを再度開く", kb: "Ctrl+Shift+T", run: () => reopenLastClosedTab() },
    { id: "desktop.reveal", label: "File: Windows エクスプローラーで表示", kb: "Shift+Alt+R", run: () => revealInExplorer(getActiveOrLastFilePath()) },
    { id: "file.copyPath", label: "File: アクティブファイルのフルパスをコピー", kb: "Shift+Alt+C", run: () => copyActiveFilePath(false) },
    { id: "file.copyRelPath", label: "File: 相対パスをコピー", run: () => copyActiveFilePath(true) },
    { id: "desktop.quit", label: "File: Gleam Studio IDE を終了", kb: "Alt+F4", run: () => api("/api/desktop/window", { body: { action: "quit" } }) },
    { id: "edit.undo", label: "Edit: 元に戻す", kb: "Ctrl+Z", run: () => editorUndo() },
    { id: "edit.redo", label: "Edit: やり直し", kb: "Ctrl+Y", run: () => editorRedo() },
    { id: "edit.cut", label: "Edit: 切り取り", kb: "Ctrl+X", run: () => editorCut() },
    { id: "edit.copy", label: "Edit: コピー", kb: "Ctrl+C", run: () => editorCopy() },
    { id: "edit.paste", label: "Edit: 貼り付け", kb: "Ctrl+V", run: () => editorPaste() },
    { id: "edit.find", label: "Edit: ファイル内を検索", kb: "Ctrl+F", run: () => toggleFindWidget(true, false) },
    { id: "edit.findNext", label: "Edit: 次の一致項目を検索", kb: "F3", run: () => stepFindMatch(1) },
    { id: "edit.findPrev", label: "Edit: 前の一致項目を検索", kb: "Shift+F3", run: () => stepFindMatch(-1) },
    { id: "edit.replace", label: "Edit: ファイル内を置換", kb: "Ctrl+H", run: () => toggleFindWidget(true, true) },
    { id: "sidebar.search", label: "Search: フォルダー内を検索", kb: "Ctrl+Shift+F", run: () => { activateSidebar("search"); $("wsSearchInput").focus(); } },
    { id: "sidebar.replace", label: "Search: フォルダー内を一括置換", kb: "Ctrl+Shift+H", run: () => { activateSidebar("search"); $("wsReplaceInput").focus(); } },
    { id: "edit.comment", label: "Edit: 行コメントの切り替え", kb: "Ctrl+/", run: () => toggleLineComment() },
    { id: "edit.blockComment", label: "Edit: ブロックコメントの切り替え", kb: "Shift+Alt+A", run: () => toggleBlockComment() },
    { id: "edit.format", label: "Format: ドキュメントのフォーマット (整形)", kb: "Shift+Alt+F", run: () => formatActiveDocument() },
    { id: "sel.all", label: "Selection: すべて選択", kb: "Ctrl+A", run: () => editorSelectAll() },
    { id: "sel.line", label: "Selection: 行の選択", kb: "Ctrl+L", run: () => editorSelectLine() },
    { id: "sel.word", label: "Selection: 単語を選択 / 次の一致へ移動", kb: "Ctrl+D", run: () => editorSelectWord() },
    { id: "sel.copyUp", label: "Selection: 行を上にコピー", kb: "Shift+Alt+↑", run: () => editorCopyLine(-1) },
    { id: "sel.copyDown", label: "Selection: 行を下にコピー", kb: "Shift+Alt+↓", run: () => editorCopyLine(1) },
    { id: "sel.moveUp", label: "Selection: 行を上に移動", kb: "Alt+↑", run: () => editorMoveLine(-1) },
    { id: "sel.moveDown", label: "Selection: 行を下に移動", kb: "Alt+↓", run: () => editorMoveLine(1) },
    { id: "sel.deleteLine", label: "Selection: 行の削除", kb: "Ctrl+Shift+K", run: () => editorDeleteLine() },
    { id: "sel.indent", label: "Selection: 行のインデント追加", kb: "Ctrl+]", run: () => editorIndentLines(false) },
    { id: "sel.outdent", label: "Selection: 行のインデント削除", kb: "Ctrl+[", run: () => editorIndentLines(true) },
    { id: "palette.open", label: "View: コマンド パレット...", kb: "Ctrl+Shift+P", run: () => openPalette("commands") },
    { id: "desktop.fullscreen", label: "View: 全画面表示の切り替え", kb: "F11", run: () => api("/api/desktop/window", { body: { action: "fullscreen" } }) },
    { id: "view.zen", label: "View: Zen Mode (集中モード) の切り替え", kb: "Ctrl+K Z", run: () => toggleZenMode() },
    { id: "view.sidebar", label: "View: プライマリ サイド バーの表示切替", kb: "Ctrl+B", run: () => toggleLeftSidebar() },
    { id: "view.inspector", label: "View: ターゲット変換コード & VM インスペクタ表示切替", kb: "Ctrl+Alt+B", run: () => toggleRightInspector() },
    { id: "view.bottom", label: "View: ボトム パネルの表示切替", kb: "Ctrl+J", run: () => toggleBottomPanel() },
    { id: "view.actionToolbar", label: "View: アクション ツールバーの表示切替", run: () => toggleActionToolbar() },
    { id: "view.statusBar", label: "View: ステータス バーの表示切替", run: () => toggleStatusBar() },
    { id: "view.minimap", label: "View: ミニマップの表示切替", run: () => toggleMinimapSetting() },
    { id: "view.wordWrap", label: "View: 折り返し表示 (Word Wrap) の切替", kb: "Alt+Z", run: () => toggleWordWrapSetting() },
    { id: "view.zoomIn", label: "View: ズームイン (文字サイズ拡大)", kb: "Ctrl+=", run: () => adjustEditorZoom(1) },
    { id: "view.zoomOut", label: "View: ズームアウト (文字サイズ縮小)", kb: "Ctrl+-", run: () => adjustEditorZoom(-1) },
    { id: "view.zoomReset", label: "View: ズームのリセット", kb: "Ctrl+0", run: () => adjustEditorZoom(0) },
    { id: "view.split", label: "View: エディターを右に分割 (左右2画面表示切替)", kb: "Ctrl+\\", run: () => toggleSplitEditorView() },
    { id: "view.splitDown", label: "View: エディターを下に分割 (上下2画面表示)", run: () => splitEditorInDirection("down") },
    { id: "view.splitOrient", label: "View: エディター分割方向の切り替え (左右 ⇄ 上下)", kb: "Alt+Shift+0", run: () => toggleSplitOrientation() },
    { id: "view.swapSplit", label: "View: 分割エディターのファイルを入れ替える (左⇄右 / 上⇄下)", run: () => swapLeftAndRightEditors() },
    { id: "view.syncScroll", label: "View: 2画面エディターの同期スクロール切り替え", run: () => toggleSyncSplitScroll() },
    { id: "view.maxEditor", label: "View: エディター表示領域の最大化 / 復元", kb: "Ctrl+K Ctrl+M", run: () => toggleMaximizeEditorArea() },
    { id: "view.resetLayout", label: "View: すべての表示領域・パネル幅を標準にリセット", run: () => resetAllWorkbenchSizes() },
    { id: "view.explorer", label: "View: エクスプローラーを表示", kb: "Ctrl+Shift+E", run: () => activateSidebar("explorer") },
    { id: "view.debug", label: "View: 実行とデバッグを表示", kb: "Ctrl+Shift+D", run: () => activateSidebar("debug") },
    { id: "view.testing", label: "View: テスト ランナーを表示", run: () => activateSidebar("testing") },
    { id: "view.outline", label: "View: アウトライン & ターゲット互換性を表示", run: () => activateSidebar("outline") },
    { id: "sidebar.packages", label: "Extensions: 拡張機能 (Hex パッケージ) を表示", kb: "Ctrl+Shift+X", run: () => { activateSidebar("packages"); $("pkgSearchInput").focus(); } },
    { id: "packages.sync", label: "Packages: gleam_stdlib・外部ライブラリの最新定義を同期 (Hex.pm)", run: () => syncExternalPackages({ upgradeLatest: true, silent: false }) },
    { id: "view.problems", label: "View: 問題 (Problems) パネルを表示", kb: "Ctrl+Shift+M", run: () => activateBottomTab("problems") },
    { id: "view.output", label: "View: 出力 (Output) パネルを表示", kb: "Ctrl+Shift+U", run: () => activateBottomTab("output") },
    { id: "view.debugConsole", label: "View: デバッグ コンソールを表示", kb: "Ctrl+Shift+Y", run: () => activateBottomTab("debug-console") },
    { id: "view.terminal", label: "Terminal: 統合ターミナルを表示 / フォーカス", kb: "Ctrl+`", run: () => { activateBottomTab("terminal"); $("termInput")?.focus(); } },
    { id: "view.repl", label: "Terminal: Gleam 対話型 REPL を表示", run: () => { activateBottomTab("repl"); $("replInput")?.focus(); } },
    { id: "go.back", label: "Go: 戻る (前の位置へ)", kb: "Alt+←", run: () => navigateHistoryStep(-1) },
    { id: "go.forward", label: "Go: 進む (次の位置へ)", kb: "Alt+→", run: () => navigateHistoryStep(1) },
    { id: "go.nextTab", label: "Go: 次のエディターへ切り替え", kb: "Ctrl+Tab", run: () => cycleOpenTabs(1) },
    { id: "go.prevTab", label: "Go: 前のエディターへ切り替え", kb: "Ctrl+Shift+Tab", run: () => cycleOpenTabs(-1) },
    { id: "go.symbol", label: "Go: ワークスペース内のシンボルへ移動...", kb: "Ctrl+Shift+O", run: () => openPalette("symbols") },
    { id: "go.definition", label: "Go: 定義へ移動", kb: "F12", run: () => goToDefinition() },
    { id: "go.defSide", label: "Go: 定義を横に開く (分割エディター)", kb: "Ctrl+K F12", run: () => openDefinitionToSide() },
    { id: "go.references", label: "Go: すべての参照を検索", kb: "Shift+F12", run: () => findAllReferences() },
    { id: "symbol.rename", label: "Refactor: シンボルの名前変更", kb: "F2", run: () => renameSymbol() },
    { id: "go.line", label: "Go: 行/列へ移動...", kb: "Ctrl+G", run: () => promptGoToLine() },
    { id: "go.nextProblem", label: "Go: 次の問題 (エラー/警告) へ移動", kb: "F8", run: () => jumpToDiagnostic(1) },
    { id: "go.prevProblem", label: "Go: 前の問題 (エラー/警告) へ移動", kb: "Shift+F8", run: () => jumpToDiagnostic(-1) },
    { id: "debug.start", label: "Run: デバッグの開始", kb: "F9", run: () => startDebugging() },
    { id: "run.project", label: "Run: デバッグなしで実行 (プロジェクト)", kb: "F5", run: () => runProject() },
    {
      id: "run.activeFile",
      label: "Run: 現在開いているファイルを実行",
      run: () => {
        const p = state.focusedEditorGroup === "right" && state.splitOpen
          ? state.secondaryPath
          : getActiveOrLastFilePath();
        if (p) runFile(p);
        else runProject();
      },
    },
    { id: "debug.stop", label: "Run: デバッグの停止", kb: "Shift+F5", run: () => { if (state.debugSession) debugStep("stop"); } },
    { id: "debug.toggleBp", label: "Run: ブレークポイントの切り替え (現在行)", run: () => toggleCurrentLineBreakpoint() },
    { id: "debug.clearBp", label: "Run: すべてのブレークポイントを削除", run: () => clearAllBreakpoints() },
    { id: "build.project", label: "Build: プロジェクトをビルド", kb: "Ctrl+Shift+B", run: () => buildProject() },
    { id: "test.run", label: "Test: 全ユニットテストを実行", run: () => runTests("", false) },
    { id: "test.compare", label: "Test: JavaScript (Node.js) vs BEAM 両ターゲット比較テスト", run: () => runTests("", true) },
    { id: "git.history", label: "Git: ソース管理グラフ & 変更履歴を開く", kb: "Ctrl+Shift+H", run: () => openGitCenter("history") },
    { id: "git.panel", label: "Git: ソース管理サイドバーを表示", kb: "Ctrl+Shift+G", run: () => activateSidebar("git") },
    { id: "git.workingDiff", label: "Git: 未コミット変更の比較差分を表示", run: () => openGitCenter("history", "__working__") },
    { id: "git.push", label: "Git: Push (ローカルコミットをリモートへ送信)", run: () => runGitQuickSync("push") },
    { id: "git.pull", label: "Git: Pull (リモートから変更を取得・統合)", run: () => runGitQuickSync("pull") },
    { id: "git.fetch", label: "Git: Fetch (リモートの最新情報を取得)", run: () => runGitQuickSync("fetch") },
    { id: "git.branches", label: "Git: ブランチ管理・切替・マージを開く", run: () => openGitCenter("branches") },
    { id: "git.remotes", label: "Git: リモート管理 (origin 等) & Push/Pull 設定を開く", run: () => openGitCenter("remotes") },
    { id: "git.repo", label: "Git: レポジトリ設定・Stash・タグ管理を開く", run: () => openGitCenter("repo") },
    { id: "git.clone", label: "Git: リモートリポジトリを Clone して開く...", run: () => promptGitCloneModal() },
    { id: "theme.cycle", label: "Preferences: 配色テーマを順送り切替", run: () => cycleTheme() },
    { id: "settings.open", label: "Preferences: IDE 設定を開く", kb: "Ctrl+,", run: () => openSettingsModal() },
    { id: "help.shortcuts", label: "Help: キーボード ショートカット一覧を開く", kb: "Ctrl+K Ctrl+S", run: () => openKeyboardShortcutsModal() },
    { id: "help.welcome", label: "Help: ようこそ / クイックスタート ガイド", run: () => openInfoModal("welcome") },
    { id: "help.diagnostics", label: "Help: ツールチェーン & ランタイム診断情報", run: () => openInfoModal("diagnostics") },
    { id: "help.about", label: "Help: バージョン情報 (About Gleam Studio IDE)", run: () => openInfoModal("about") },
  ];

  // ==================== AUTHENTIC VS CODE 9-MENU ENGINE ====================
  function buildRecentMenuItems() {
    const items = [];
    const ideSiblings = (state.siblingDirs || []).filter(
      (d) => d.path && d.path.toLowerCase() !== (state.workspaceDir || "").toLowerCase()
    );
    if (ideSiblings.length > 0) {
      for (const sib of ideSiblings.slice(0, 6)) {
        items.push({
          label: `${sib.hasGleamToml ? "✦ " : "📁 "}${sib.name}`,
          sublabel: `IDE格納場所内 · ${sib.path}`,
          run: () => openWorkspaceDirectory(sib.path),
        });
      }
      items.push({ sep: true });
    }

    const recWs = (state.recentWorkspaces || []).filter(
      (p) => p && !ideSiblings.some((s) => s.path.toLowerCase() === p.toLowerCase())
    );
    for (const wsPath of recWs.slice(0, 6)) {
      const leaf = wsPath.replace(/[\\/]+$/, "").split(/[\\/]/).pop() || wsPath;
      const isCur = wsPath.toLowerCase() === (state.workspaceDir || "").toLowerCase();
      items.push({
        label: `📂 ${leaf}${isCur ? " (現在開いています)" : ""}`,
        sublabel: wsPath,
        checked: () => isCur,
        run: () => { if (!isCur) openWorkspaceDirectory(wsPath); },
      });
    }

    if ((state.recentFiles || []).length > 0) {
      if (items.length > 0 && !items[items.length - 1].sep) items.push({ sep: true });
      for (const f of state.recentFiles.slice(0, 6)) {
        items.push({
          label: `${fileIcon(f, false, false)} ${f}`,
          run: () => openFile(f),
        });
      }
    }

    if (items.length > 0) {
      if (!items[items.length - 1].sep) items.push({ sep: true });
      items.push({
        label: "最近開いた履歴をクリア",
        run: () => {
          state.recentWorkspaces = [state.workspaceDir].filter(Boolean);
          state.recentFiles = [];
          localStorage.removeItem("gleam_ide_recent_ws");
          localStorage.removeItem("gleam_ide_recent_files");
          toast("最近開いた項目の履歴をクリアしました");
        },
      });
    } else {
      items.push({ label: "(履歴はまだありません)", disabled: () => true });
    }
    return items;
  }

  function buildTopMenuDefinitions() {
    const hasTab = () => Boolean(getActiveTab());
    const hasFileTab = () => {
      const t = getActiveTab();
      return Boolean(t && t.kind !== "package" && t.kind !== "git");
    };
    const hasEditor = () => hasActiveCodeEditor();
    const hasDbg = () => Boolean(state.debugSession && state.debugSession.status === "paused");

    const themeChoices = [
      { id: "vscode-dark", name: "VS Code Dark Modern (既定)" },
      { id: "one-dark", name: "One Dark Pro" },
      { id: "catppuccin", name: "Catppuccin Mocha" },
      { id: "lucy-dark", name: "Gleam Muted Rose Dark" },
      { id: "github-light", name: "VS Code Light Modern" },
    ].map((th) => ({
      label: th.name,
      checked: () => (state.settings.theme || "vscode-dark") === th.id,
      run: () => setColorTheme(th.id),
    }));

    return [
      {
        id: "file",
        title: "ファイル",
        items: [
          { label: "新しいテキスト ファイル", kb: "Ctrl+N", run: () => promptNewFile("src/") },
          { label: "新しい Gleam プロジェクト...", kb: "Ctrl+Alt+N", run: () => openNewProjectModal() },
          { label: "新しいフォルダー...", run: () => promptNewFolder("src/") },
          { sep: true },
          { label: "ファイルを開く...", kb: "Ctrl+P", run: () => openPalette("files") },
          {
            label: "フォルダーを開く...",
            sublabel: state.ideBaseDir ? `開始場所: ${state.ideBaseDir}` : "IDE格納場所から選択",
            kb: "Ctrl+O",
            run: () => promptOpenWorkspace(),
          },
          {
            label: "IDE内フォルダー一覧から開く...",
            kb: "Ctrl+K Ctrl+O",
            run: () => promptOpenWorkspace({ useInIdeBrowser: true }),
          },
          { label: "最近開いた項目を開く", submenu: buildRecentMenuItems },
          { sep: true },
          { label: "保存", kb: "Ctrl+S", disabled: () => !hasFileTab(), run: () => saveActiveFile() },
          { label: "名前を付けて保存...", kb: "Ctrl+Shift+Alt+S", disabled: () => !hasFileTab(), run: () => saveActiveFileAs() },
          { label: "すべて保存", kb: "Ctrl+Shift+S", disabled: () => state.tabs.length === 0, run: () => saveAllFiles() },
          { sep: true },
          { label: "自動保存 (Auto Save)", checked: () => Boolean(state.settings.autoSave), run: () => toggleAutoSaveSetting() },
          {
            label: "ユーザー設定",
            submenu: [
              { label: "設定...", kb: "Ctrl+,", run: () => openSettingsModal() },
              { label: "キーボード ショートカット...", kb: "Ctrl+K Ctrl+S", run: () => openKeyboardShortcutsModal() },
              { sep: true },
              { label: "配色テーマ", submenu: themeChoices },
            ],
          },
          { sep: true },
          { label: "ファイルの再読み込み (Revert)", disabled: () => !hasFileTab(), run: () => revertActiveFileFromDisk() },
          { label: "エクスプローラーで表示", kb: "Shift+Alt+R", run: () => revealInExplorer(getActiveOrLastFilePath()) },
          { label: "パスをコピー", kb: "Shift+Alt+C", run: () => copyActiveFilePath(false) },
          { label: "相対パスをコピー", disabled: () => !getActiveOrLastFilePath(), run: () => copyActiveFilePath(true) },
          { sep: true },
          { label: "エディターを閉じる", kb: "Ctrl+W", disabled: () => !hasTab(), run: () => closeActiveTab() },
          { label: "保存したものを閉じる", kb: "Ctrl+K U", disabled: () => !state.tabs.some((t) => !t.pinned && !isTabDirty(t)), run: () => closeSavedTabs("left") },
          { label: "すべてのエディターを閉じる", kb: "Ctrl+K Ctrl+W", disabled: () => state.tabs.length === 0 && state.rightTabs.length === 0, run: () => closeAllTabs() },
          { label: "閉じたタブを再度開く", kb: "Ctrl+Shift+T", disabled: () => state.closedTabsHistory.length === 0, run: () => reopenLastClosedTab() },
          { sep: true },
          { label: "終了", kb: "Alt+F4", run: () => api("/api/desktop/window", { body: { action: "quit" } }) },
        ],
      },
      {
        id: "edit",
        title: "編集",
        items: [
          { label: "元に戻す", kb: "Ctrl+Z", disabled: () => !hasEditor(), run: () => editorUndo() },
          { label: "やり直し", kb: "Ctrl+Y", disabled: () => !hasEditor(), run: () => editorRedo() },
          { sep: true },
          { label: "切り取り", kb: "Ctrl+X", disabled: () => !hasEditor(), run: () => editorCut() },
          { label: "コピー", kb: "Ctrl+C", disabled: () => !hasEditor(), run: () => editorCopy() },
          { label: "貼り付け", kb: "Ctrl+V", disabled: () => !hasEditor(), run: () => editorPaste() },
          { sep: true },
          { label: "検索", kb: "Ctrl+F", disabled: () => !hasTab(), run: () => toggleFindWidget(true, false) },
          { label: "置換", kb: "Ctrl+H", disabled: () => !hasEditor(), run: () => toggleFindWidget(true, true) },
          { label: "次を検索", kb: "F3", disabled: () => !hasEditor(), run: () => stepFindMatch(1) },
          { label: "前を検索", kb: "Shift+F3", disabled: () => !hasEditor(), run: () => stepFindMatch(-1) },
          { sep: true },
          { label: "フォルダー内を検索", kb: "Ctrl+Shift+F", run: () => { activateSidebar("search"); $("wsSearchInput").focus(); } },
          { label: "フォルダー内を置換", kb: "Ctrl+Shift+H", run: () => { activateSidebar("search"); $("wsReplaceInput").focus(); } },
          { sep: true },
          { label: "行コメントの切り替え", kb: "Ctrl+/", disabled: () => !hasEditor(), run: () => toggleLineComment() },
          { label: "ブロック コメントの切り替え", kb: "Shift+Alt+A", disabled: () => !hasEditor(), run: () => toggleBlockComment() },
          { label: "ドキュメントのフォーマット", kb: "Shift+Alt+F", disabled: () => !hasFileTab(), run: () => formatActiveDocument() },
        ],
      },
      {
        id: "selection",
        title: "選択",
        items: [
          { label: "すべて選択", kb: "Ctrl+A", disabled: () => !hasEditor(), run: () => editorSelectAll() },
          { label: "行の選択", kb: "Ctrl+L", disabled: () => !hasEditor(), run: () => editorSelectLine() },
          { label: "単語の選択 / 次の一致を検索", kb: "Ctrl+D", disabled: () => !hasEditor(), run: () => editorSelectWord() },
          { sep: true },
          { label: "行を上にコピー", kb: "Shift+Alt+↑", disabled: () => !hasEditor(), run: () => editorCopyLine(-1) },
          { label: "行を下にコピー", kb: "Shift+Alt+↓", disabled: () => !hasEditor(), run: () => editorCopyLine(1) },
          { label: "行を上に移動", kb: "Alt+↑", disabled: () => !hasEditor(), run: () => editorMoveLine(-1) },
          { label: "行を下に移動", kb: "Alt+↓", disabled: () => !hasEditor(), run: () => editorMoveLine(1) },
          { label: "行の削除", kb: "Ctrl+Shift+K", disabled: () => !hasEditor(), run: () => editorDeleteLine() },
          { sep: true },
          { label: "インデントの追加", kb: "Ctrl+]", disabled: () => !hasEditor(), run: () => editorIndentLines(false) },
          { label: "インデントの削除", kb: "Ctrl+[", disabled: () => !hasEditor(), run: () => editorIndentLines(true) },
        ],
      },
      {
        id: "view",
        title: "表示",
        items: [
          { label: "コマンド パレット...", kb: "Ctrl+Shift+P", run: () => openPalette("commands") },
          { label: "外観を開く", submenu: [
            { label: "全画面表示", kb: "F11", run: () => api("/api/desktop/window", { body: { action: "fullscreen" } }) },
            { label: "Zen Mode (集中モード)", kb: "Ctrl+K Z", checked: () => state.zenMode, run: () => toggleZenMode() },
            { sep: true },
            { label: "アクション ツールバー", checked: () => state.showActionToolbar, run: () => toggleActionToolbar() },
            { label: "プライマリ サイド バー", kb: "Ctrl+B", checked: () => !$("leftSidebar")?.classList.contains("collapsed"), run: () => toggleLeftSidebar() },
            { label: "ターゲット出力インスペクタ", kb: "Ctrl+Alt+B", checked: () => !$("inspectorPane")?.classList.contains("hidden"), run: () => toggleRightInspector() },
            { label: "パネル (下部コンソール)", kb: "Ctrl+J", checked: () => !$("bottomPanel")?.classList.contains("hidden"), run: () => toggleBottomPanel() },
            { label: "ステータス バー", checked: () => state.showStatusBar, run: () => toggleStatusBar() },
            { sep: true },
            { label: "ミニマップ", checked: () => Boolean(state.settings.minimap), run: () => toggleMinimapSetting() },
            { label: "折り返し表示 (Word Wrap)", kb: "Alt+Z", checked: () => Boolean(state.settings.wordWrap), run: () => toggleWordWrapSetting() },
            { label: "build/ 生成物をツリーに表示", checked: () => Boolean(state.settings.includeBuild), run: () => $("btnToggleBuildFiles")?.click() },
            { sep: true },
            { label: "拡大 (ズームイン)", kb: "Ctrl+=", run: () => adjustEditorZoom(1) },
            { label: "縮小 (ズームアウト)", kb: "Ctrl+-", run: () => adjustEditorZoom(-1) },
            { label: "ズームのリセット", kb: "Ctrl+0", run: () => adjustEditorZoom(0) },
          ] },
          { label: "エディターのレイアウト", submenu: [
            { label: "右に分割表示 (左右2画面)", kb: "Ctrl+\\", checked: () => state.splitOpen && state.splitOrientation !== "vertical", run: () => splitEditorInDirection("right") },
            { label: "下に分割表示 (上下2画面)", checked: () => state.splitOpen && state.splitOrientation === "vertical", run: () => splitEditorInDirection("down") },
            { label: "分割方向の切り替え (左右 ⇄ 上下)", kb: "Alt+Shift+0", disabled: () => !state.splitOpen, run: () => toggleSplitOrientation() },
            { label: "エディターグループを入れ替える (左⇄右 / 上⇄下)", disabled: () => !state.splitOpen, run: () => swapLeftAndRightEditors() },
            { label: "2画面間の同期スクロール", checked: () => Boolean(state.syncSplitScroll), disabled: () => !state.splitOpen, run: () => toggleSyncSplitScroll() },
            { sep: true },
            { label: "アクティブなエディター領域を最大化 / 復元", kb: "Ctrl+K Ctrl+M", checked: () => Boolean(state.maximizedGroup || state.editorAreaMaximized), run: () => toggleMaximizeEditorArea() },
            { label: "単一エディター (1画面) に戻す", disabled: () => !state.splitOpen, run: () => { state.splitOpen = false; state.maximizedGroup = ""; renderTabs(); renderSecondarySplit(); } },
            { label: "分割比率を 50:50 にリセット", disabled: () => !state.splitOpen, run: () => resetSplitRatio() },
            { label: "すべてのパネル幅・高さを標準にリセット", run: () => resetAllWorkbenchSizes() },
          ] },
          { sep: true },
          { label: "エクスプローラー", kb: "Ctrl+Shift+E", run: () => activateSidebar("explorer") },
          { label: "検索", kb: "Ctrl+Shift+F", run: () => { activateSidebar("search"); $("wsSearchInput").focus(); } },
          { label: "ソース管理 (Git)", kb: "Ctrl+Shift+G", run: () => activateSidebar("git") },
          { label: "Git 変更履歴グラフ", kb: "Ctrl+Shift+H", run: () => openGitCenter("history") },
          { label: "実行とデバッグ", kb: "Ctrl+Shift+D", run: () => activateSidebar("debug") },
          { label: "テスト ランナー", run: () => activateSidebar("testing") },
          { label: "アウトライン & ターゲット互換性", run: () => activateSidebar("outline") },
          { label: "拡張機能 (Hex パッケージ)", kb: "Ctrl+Shift+X", run: () => { activateSidebar("packages"); $("pkgSearchInput").focus(); } },
          { sep: true },
          { label: "問題 (Problems)", kb: "Ctrl+Shift+M", run: () => activateBottomTab("problems") },
          { label: "出力 (Output)", kb: "Ctrl+Shift+U", run: () => activateBottomTab("output") },
          { label: "デバッグ コンソール", kb: "Ctrl+Shift+Y", run: () => activateBottomTab("debug-console") },
          { label: "ターミナル", kb: "Ctrl+`", run: () => { activateBottomTab("terminal"); $("termInput")?.focus(); } },
          { label: "Gleam REPL", run: () => { activateBottomTab("repl"); $("replInput")?.focus(); } },
        ],
      },
      {
        id: "go",
        title: "移動",
        items: [
          { label: "戻る", kb: "Alt+←", disabled: () => state.navIndex <= 0, run: () => navigateHistoryStep(-1) },
          { label: "進む", kb: "Alt+→", disabled: () => state.navIndex < 0 || state.navIndex >= state.navHistory.length - 1, run: () => navigateHistoryStep(1) },
          { label: "次のエディター", kb: "Ctrl+Tab", disabled: () => state.tabs.length <= 1, run: () => cycleOpenTabs(1) },
          { label: "前のエディター", kb: "Ctrl+Shift+Tab", disabled: () => state.tabs.length <= 1, run: () => cycleOpenTabs(-1) },
          { sep: true },
          { label: "ファイルへ移動...", kb: "Ctrl+P", run: () => openPalette("files") },
          { label: "ワークスペース内のシンボルへ移動...", kb: "Ctrl+Shift+O", run: () => openPalette("symbols") },
          { sep: true },
          { label: "定義へ移動", kb: "F12", disabled: () => !hasEditor(), run: () => goToDefinition() },
          { label: "定義を横に開く (分割表示)", kb: "Ctrl+K F12", disabled: () => !hasEditor(), run: () => openDefinitionToSide() },
          { label: "すべての参照を検索", kb: "Shift+F12", disabled: () => !hasEditor(), run: () => findAllReferences() },
          { label: "シンボルの名前変更", kb: "F2", disabled: () => !hasEditor(), run: () => renameSymbol() },
          { sep: true },
          { label: "行/列へ移動...", kb: "Ctrl+G", disabled: () => !hasEditor(), run: () => promptGoToLine() },
          { label: "次の問題へ移動", kb: "F8", run: () => jumpToDiagnostic(1) },
          { label: "前の問題へ移動", kb: "Shift+F8", run: () => jumpToDiagnostic(-1) },
        ],
      },
      {
        id: "run",
        title: "実行",
        items: [
          { label: "デバッグの開始", kb: "F9", run: () => startDebugging() },
          { label: "デバッグなしで実行 (プロジェクト)", kb: "F5", run: () => runProject() },
          {
            label: "▶ アクティブファイルを実行",
            disabled: () => {
              const p = state.focusedEditorGroup === "right" && state.splitOpen
                ? state.secondaryPath
                : getActiveOrLastFilePath();
              return !isRunnableFilePath(p);
            },
            run: () => {
              const p = state.focusedEditorGroup === "right" && state.splitOpen
                ? state.secondaryPath
                : getActiveOrLastFilePath();
              if (p) runFile(p);
            },
          },
          { label: "デバッグの停止", kb: "Shift+F5", disabled: () => !state.debugSession, run: () => debugStep("stop") },
          { sep: true },
          { label: "続行 (Continue)", kb: "F5", disabled: () => !hasDbg(), run: () => debugStep("continue") },
          { label: "ステップ オーバー", kb: "F10", disabled: () => !hasDbg(), run: () => debugStep("step_over") },
          { label: "ステップ イン", kb: "F11", disabled: () => !hasDbg(), run: () => debugStep("step_into") },
          { label: "ステップ アウト", kb: "Shift+F11", disabled: () => !hasDbg(), run: () => debugStep("step_out") },
          { sep: true },
          { label: "ブレークポイントの切り替え", disabled: () => !hasEditor(), run: () => toggleCurrentLineBreakpoint() },
          { label: "すべてのブレークポイントを削除", run: () => clearAllBreakpoints() },
          { sep: true },
          { label: "プロジェクトをビルド", kb: "Ctrl+Shift+B", run: () => buildProject() },
          { label: "外部ライブラリ最新定義を同期 (Hex.pm)", run: () => syncExternalPackages({ upgradeLatest: true, silent: false }) },
          { label: "すべてのユニットテストを実行", run: () => runTests("", false) },
          { label: "両ターゲット比較テスト (JS vs BEAM)", run: () => runTests("", true) },
          { sep: true },
          { label: "⚡ BEAM (Erlang/OTP) モード", checked: () => state.config.target !== "javascript", run: () => switchTargetMode("erlang") },
          { label: "🟨 JavaScript (ESM) モード", checked: () => state.config.target === "javascript", run: () => switchTargetMode("javascript") },
        ],
      },
      {
        id: "terminal",
        title: "ターミナル",
        items: [
          { label: "新しいターミナル / フォーカス", kb: "Ctrl+`", run: () => { activateBottomTab("terminal"); $("termInput")?.focus(); } },
          { label: "Gleam 対話型 REPL を開く", run: () => { activateBottomTab("repl"); $("replInput")?.focus(); } },
          { label: "出力パネルを開く", kb: "Ctrl+Shift+U", run: () => activateBottomTab("output") },
          { sep: true },
          { label: "ビルド タスクの実行 (gleam build)", kb: "Ctrl+Shift+B", run: () => buildProject() },
          { label: "実行タスクの開始 (gleam run)", kb: "F5", run: () => runProject() },
          { label: "テスト タスクの実行 (gleam test)", run: () => runTests("", false) },
          { label: "フォーマット タスクの実行 (gleam format)", kb: "Shift+Alt+F", disabled: () => !hasFileTab(), run: () => formatActiveDocument() },
          { sep: true },
          { label: "ターミナルとコンソール出力をクリア", run: () => $("btnClearConsole")?.click() },
          { label: "パネルの最大化 / 標準サイズ切替", run: () => $("bottomPanel")?.classList.toggle("maximized") },
        ],
      },
      {
        id: "git",
        title: "Git",
        items: [
          { label: "ソース管理グラフ & 変更履歴...", kb: "Ctrl+Shift+H", run: () => openGitCenter("history") },
          { label: "ソース管理サイドバーを表示", kb: "Ctrl+Shift+G", run: () => activateSidebar("git") },
          { label: "未コミット変更の比較差分を表示", run: () => openGitCenter("history", "__working__") },
          { sep: true },
          { label: "すべての変更をステージ (git add -A)", disabled: () => !state.git?.isRepo, run: async () => {
            const res = await api("/api/git/stage", { body: { all: true } });
            state.git = res.git; state.tree = res.tree; renderGitPanel(); renderFileTree(); toast("すべての変更をステージしました");
          } },
          { label: "コミットメッセージ入力欄へ移動", disabled: () => !state.git?.isRepo, run: () => { activateSidebar("git"); state.gitSideTopOpen = true; renderGitPanel(); $("gitCommitMsg")?.focus(); } },
          { sep: true },
          { label: "⬆ Push (リモートへ送信)", run: () => runGitQuickSync("push") },
          { label: "⬇ Pull (リモートから取得・統合)", run: () => runGitQuickSync("pull") },
          { label: "↻ Fetch (リモート最新情報を取得)", run: () => runGitQuickSync("fetch") },
          { sep: true },
          { label: "🌿 ブランチ管理・切替・マージ...", run: () => openGitCenter("branches") },
          { label: "🌐 リモート管理 (origin 等)...", run: () => openGitCenter("remotes") },
          { label: "🏛 レポジトリ設定・Stash・タグ...", run: () => openGitCenter("repo") },
          { sep: true },
          { label: "📥 リポジトリを Clone して開く...", run: () => promptGitCloneModal() },
        ],
      },
      {
        id: "help",
        title: "ヘルプ",
        items: [
          { label: "ようこそ (クイックスタート)", run: () => openInfoModal("welcome") },
          { label: "コマンド パレット...", kb: "Ctrl+Shift+P", run: () => openPalette("commands") },
          { label: "キーボード ショートカット一覧...", kb: "Ctrl+K Ctrl+S", run: () => openKeyboardShortcutsModal() },
          { sep: true },
          { label: "ツールチェーン & ランタイム環境診断...", run: () => openInfoModal("diagnostics") },
          { label: "gleam_stdlib・外部ライブラリの最新定義を同期 (Hex.pm)", run: () => syncExternalPackages({ upgradeLatest: true, silent: false }) },
          { label: "設定を開く...", kb: "Ctrl+,", run: () => openSettingsModal() },
          { sep: true },
          { label: "バージョン情報 (About Gleam Studio IDE)", run: () => openInfoModal("about") },
        ],
      },
    ];
  }

  function closeAllTopMenus() {
    state.activeTopMenuId = null;
    document.querySelectorAll("#menubar .menu-item.open").forEach((el) => {
      el.classList.remove("open");
    });
  }

  function renderMenuEntriesInto(panelEl, rawItems) {
    panelEl.innerHTML = "";
    const items = typeof rawItems === "function" ? rawItems() : rawItems;
    for (const def of items || []) {
      if (def.sep) {
        const hr = document.createElement("hr");
        hr.className = "menu-sep";
        panelEl.appendChild(hr);
        continue;
      }

      const isDisabled = typeof def.disabled === "function" ? Boolean(def.disabled()) : Boolean(def.disabled);
      const isChecked = typeof def.checked === "function" ? Boolean(def.checked()) : Boolean(def.checked);
      const hasSubmenu = Boolean(def.submenu);

      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "menu-entry" + (isDisabled ? " disabled" : "");
      btn.dataset.hasSubmenu = hasSubmenu ? "1" : "0";

      const checkSpan = document.createElement("span");
      checkSpan.className = "menu-check";
      checkSpan.textContent = isChecked ? "✓" : "";

      const labelWrap = document.createElement("span");
      labelWrap.className = "menu-label-wrap";
      const mainLbl = document.createElement("span");
      mainLbl.className = "menu-label-text";
      mainLbl.textContent = def.label || "";
      labelWrap.appendChild(mainLbl);
      if (def.sublabel) {
        const subLbl = document.createElement("span");
        subLbl.className = "menu-sublabel";
        subLbl.textContent = def.sublabel;
        labelWrap.appendChild(subLbl);
      }

      const rightEl = document.createElement(hasSubmenu ? "span" : "kbd");
      if (hasSubmenu) {
        rightEl.className = "menu-chevron";
        rightEl.textContent = "▸";
      } else {
        rightEl.textContent = def.kb || "";
      }

      btn.append(checkSpan, labelWrap, rightEl);

      if (hasSubmenu && !isDisabled) {
        const subPanel = document.createElement("div");
        subPanel.className = "menu-submenu-panel";
        btn.appendChild(subPanel);

        const openSub = () => {
          Array.from(panelEl.children).forEach((sib) => {
            if (sib !== btn) sib.classList?.remove("submenu-open", "focused");
          });
          if (!btn.classList.contains("submenu-open")) {
            renderMenuEntriesInto(subPanel, def.submenu);
            btn.classList.add("submenu-open");
            requestAnimationFrame(() => {
              const rect = subPanel.getBoundingClientRect();
              subPanel.classList.toggle("flip-left", rect.right > window.innerWidth - 8);
            });
          }
        };

        btn.addEventListener("mouseenter", openSub);
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          openSub();
        });
      } else {
        btn.addEventListener("mouseenter", () => {
          Array.from(panelEl.children).forEach((sib) => {
            sib.classList?.remove("submenu-open", "focused");
          });
        });
        btn.addEventListener("click", (e) => {
          e.stopPropagation();
          if (isDisabled) return;
          closeAllTopMenus();
          if (typeof def.run === "function") def.run();
        });
      }

      panelEl.appendChild(btn);
    }
  }

  function openTopMenuById(menuId, focusFirstItem = false) {
    const defs = buildTopMenuDefinitions();
    const targetDef = defs.find((d) => d.id === menuId);
    if (!targetDef) return;

    state.activeTopMenuId = menuId;
    document.querySelectorAll("#menubar > .menu-item").forEach((itemEl) => {
      const isMatch = itemEl.dataset.menu === menuId;
      itemEl.classList.toggle("open", isMatch);
      if (isMatch) {
        const dropdown = itemEl.querySelector(".menu-dropdown");
        renderMenuEntriesInto(dropdown, targetDef.items);
        if (focusFirstItem) {
          const first = dropdown.querySelector(".menu-entry:not(.disabled)");
          if (first) first.classList.add("focused");
        }
      }
    });
  }

  function initVSCodeMenubar() {
    const bar = $("menubar");
    if (!bar) return;
    bar.innerHTML = "";
    const defs = buildTopMenuDefinitions();
    for (const def of defs) {
      const itemEl = document.createElement("div");
      itemEl.className = "menu-item";
      itemEl.dataset.menu = def.id;
      itemEl.setAttribute("role", "menuitem");
      itemEl.innerHTML = `<span>${escapeHTML(def.title)}</span><div class="menu-dropdown"></div>`;

      itemEl.addEventListener("mousedown", (e) => {
        if (e.target.closest(".menu-dropdown")) return;
        e.preventDefault();
        if (state.activeTopMenuId === def.id) {
          closeAllTopMenus();
        } else {
          openTopMenuById(def.id, false);
        }
      });

      // VS Code Hover-Glide: moving across top menus while any menu is open switches instantaneously!
      itemEl.addEventListener("mouseenter", () => {
        if (state.activeTopMenuId && state.activeTopMenuId !== def.id) {
          openTopMenuById(def.id, false);
        }
      });

      bar.appendChild(itemEl);
    }
  }

  async function openPalette(mode = "commands") {
    state.paletteMode = mode;
    const overlay = $("paletteOverlay");
    const input = $("paletteInput");
    overlay.classList.remove("hidden");
    input.value = "";
    if (mode === "commands") input.placeholder = "> コマンド名を入力...";
    else if (mode === "files") input.placeholder = "ファイル名を入力してジャンプ...";
    else if (mode === "symbols") {
      input.placeholder = "@ シンボル名 (関数・型・コンストラクタ) を検索...";
      const res = await api("/api/intel/symbols");
      state.allWorkspaceSymbols = res.symbols || [];
    }
    state.paletteIndex = 0;
    renderPaletteList("");
    input.focus();
  }

  function renderPaletteList(query) {
    const q = query.toLowerCase().trim();
    const list = $("paletteList");
    list.innerHTML = "";
    let items = [];

    if (state.paletteMode === "commands") {
      items = COMMANDS.filter((c) => !q || c.label.toLowerCase().includes(q)).map((c) => ({
        label: c.label,
        right: c.kb || "",
        action: c.run,
      }));
    } else if (state.paletteMode === "files") {
      const files = flattenTreeFiles(state.tree);
      items = files.filter((f) => !q || f.toLowerCase().includes(q)).map((f) => ({
        label: fileIcon(f, false, false) + " " + f,
        right: "",
        action: () => openFile(f),
      }));
    } else if (state.paletteMode === "symbols") {
      items = (state.allWorkspaceSymbols || [])
        .filter((s) => !q || s.name.toLowerCase().includes(q))
        .map((s) => ({
          label: `${s.kind === "type" ? "◆" : "ƒ"} ${s.name} — ${s.signature}`,
          right: `${s.file}:${s.span?.start?.line || 1}`,
          action: () => openFile(s.file, s.nameSpan?.start?.line || 1, 1),
        }));
    }

    state.paletteItems = items;
    state.paletteIndex = Math.min(state.paletteIndex, Math.max(0, items.length - 1));

    items.forEach((it, idx) => {
      const row = document.createElement("div");
      row.className = "palette-item" + (idx === state.paletteIndex ? " selected" : "");
      row.innerHTML = `<span>${escapeHTML(it.label)}</span><kbd style="color:var(--text-dim);font-size:11px">${escapeHTML(it.right)}</kbd>`;
      row.onclick = () => {
        $("paletteOverlay").classList.add("hidden");
        it.action();
      };
      list.appendChild(row);
    });
  }

  // ==================== AUTHENTIC VS CODE IN-FILE FIND & REPLACE ENGINE ====================
  const MAX_FIND_MATCHES = 10000;

  function escapeRegExpLiteral(str) {
    return String(str).replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  }

  function isFindWordChar(ch) {
    if (!ch) return false;
    return /[A-Za-z0-9_$@]/.test(ch) || ch.charCodeAt(0) > 127;
  }

  function recordFindHistory(listName, val) {
    const clean = (val || "").trim();
    if (!clean) return;
    const arr = findState[listName];
    const existing = arr.indexOf(val);
    if (existing >= 0) arr.splice(existing, 1);
    arr.push(val);
    if (arr.length > 30) arr.shift();
    findState[listName === "history" ? "historyIdx" : "replaceHistoryIdx"] = arr.length;
  }

  function getFindTargetContext(groupOverride = "") {
    const wantRight =
      (groupOverride || findState.group) === "right" &&
      state.splitOpen &&
      state.secondaryMode === "file" &&
      secTextarea &&
      !$("secondaryCodePane")?.classList.contains("hidden");

    if (wantRight) {
      return {
        group: "right",
        ta: secTextarea,
        overlayEl: secFindOverlay,
        highlightEl: secHighlightContent,
        stageEl: $("secondaryStage"),
        syncScrollFn: syncSecondaryEditorScroll,
        drawMinimapFn: drawSecondaryMinimapViewport,
        path: state.secondaryPath,
      };
    }
    return {
      group: "left",
      ta: textarea,
      overlayEl: findOverlay,
      highlightEl: highlightContent,
      stageEl: $("primaryStage"),
      syncScrollFn: syncEditorScroll,
      drawMinimapFn: drawMinimapViewport,
      path: state.activePath,
    };
  }

  function dockFindWidgetToGroup(group) {
    const w = $("findWidget");
    if (!w) return;
    const ctx = getFindTargetContext(group);
    if (ctx.stageEl && w.parentElement !== ctx.stageEl) {
      ctx.stageEl.appendChild(w);
    }
    w.style.setProperty("--find-input-width", `${findState.inputWidthPx}px`);
  }

  function clearFindMatchOverlays() {
    if (findOverlay) findOverlay.innerHTML = "";
    if (secFindOverlay) secFindOverlay.innerHTML = "";
  }

  function computeSelectionRangeFromOffsets(src, startOffset, endOffset) {
    const s = Math.max(0, Math.min(startOffset, endOffset));
    const e = Math.max(s, Math.max(startOffset, endOffset));
    const startLine = src.slice(0, s).split("\n").length;
    let adjEnd = e;
    if (adjEnd > s && src[adjEnd - 1] === "\n") adjEnd--;
    const endLine = src.slice(0, adjEnd).split("\n").length;

    // Expand to full start-of-line .. end-of-line boundaries just like VS Code "Find in Selection"
    const lines = src.split("\n");
    let lineStartOff = 0;
    for (let i = 0; i < startLine - 1 && i < lines.length; i++) {
      lineStartOff += lines[i].length + 1;
    }
    let lineEndOff = lineStartOff;
    for (let i = startLine - 1; i <= endLine - 1 && i < lines.length; i++) {
      lineEndOff += lines[i].length + (i < endLine - 1 ? 1 : 0);
    }
    return {
      startOffset: lineStartOff,
      endOffset: lineEndOff,
      startLine,
      endLine,
    };
  }

  function syncFindWidgetChrome() {
    const expBtn = $("btnToggleFindReplace");
    const repRow = $("findReplaceRow");
    if (expBtn) {
      expBtn.textContent = findState.replaceOpen ? "▾" : "▸";
      expBtn.setAttribute("aria-expanded", String(findState.replaceOpen));
    }
    if (repRow) {
      repRow.classList.toggle("hidden", !findState.replaceOpen);
    }

    $("btnFindMatchCase")?.classList.toggle("active", findState.matchCase);
    $("btnFindWholeWord")?.classList.toggle("active", findState.wholeWord);
    $("btnFindRegex")?.classList.toggle("active", findState.useRegex);
    $("btnFindInSelection")?.classList.toggle("active", findState.inSelection);
    $("btnReplacePreserveCase")?.classList.toggle("active", findState.preserveCase);

    const errBanner = $("findRegexError");
    const findShell = $("findInputShell");
    if (findState.regexError) {
      findShell?.classList.add("has-error");
      if (errBanner) {
        errBanner.textContent = `正規表現エラー: ${findState.regexError}`;
        errBanner.classList.remove("hidden");
      }
    } else {
      findShell?.classList.remove("has-error");
      errBanner?.classList.add("hidden");
    }

    const countEl = $("findCount");
    const q = $("findInput")?.value || "";
    const total = findState.matches.length;
    const hasMatches = total > 0;
    if (countEl) {
      if (!q || findState.regexError) {
        countEl.textContent = "結果なし";
        countEl.classList.remove("no-results");
      } else if (!hasMatches) {
        countEl.textContent = "結果なし";
        countEl.classList.add("no-results");
      } else {
        const suffix = total >= MAX_FIND_MATCHES ? "+" : "";
        countEl.textContent = `${findState.activeIndex + 1} / ${total}${suffix}`;
        countEl.classList.remove("no-results");
      }
    }

    if ($("btnFindPrev")) $("btnFindPrev").disabled = !hasMatches;
    if ($("btnFindNext")) $("btnFindNext").disabled = !hasMatches;
    if ($("btnReplaceOne")) $("btnReplaceOne").disabled = !hasMatches;
    if ($("btnReplaceFileAll")) $("btnReplaceFileAll").disabled = !hasMatches;
  }

  function toggleFindWidget(show, expandReplace = null) {
    if (!show) {
      closeFindWidget({ focusEditor: true });
      return;
    }

    const wantRight =
      state.splitOpen &&
      state.focusedEditorGroup === "right" &&
      state.secondaryMode === "file" &&
      secTextarea &&
      !$("secondaryCodePane")?.classList.contains("hidden");
    const targetGroup = wantRight ? "right" : "left";

    if (targetGroup === "left") {
      const cur = getActiveTab();
      if (cur && (cur.fileKind === "binary" || cur.forceHex)) {
        const hexInp = $("hexSearchInput");
        if (hexInp) { hexInp.focus(); hexInp.select(); return; }
      }
      if (cur && cur.fileKind === "csv" && cur.csvMode !== "raw") {
        const csvInp = $("csvFilterInput");
        if (csvInp) { csvInp.focus(); csvInp.select(); return; }
      }
      if (cur && cur.kind === "git") {
        const gitInp = $("gitHistSearchInput");
        if (gitInp) { gitInp.focus(); gitInp.select(); return; }
      }
      if (cur && cur.kind === "package") {
        activateSidebar("packages");
        const pkgInp = $("pkgSearchInput");
        if (pkgInp) { pkgInp.focus(); pkgInp.select(); return; }
      }
      if (!isTabUsingCodeEditor(cur)) return;
    }

    const w = $("findWidget");
    const findEl = $("findInput");
    const repEl = $("replaceInput");
    if (!w || !findEl || !repEl) return;

    const wasOpenInSameGroup = findState.open && findState.group === targetGroup;
    const widgetHadFocus = w.contains(document.activeElement);

    if (findState.open && findState.group !== targetGroup) {
      clearFindMatchOverlays();
    }

    findState.open = true;
    findState.group = targetGroup;
    if (expandReplace === true) {
      findState.replaceOpen = true;
    } else if (!wasOpenInSameGroup && expandReplace === false) {
      findState.replaceOpen = false;
    }

    dockFindWidgetToGroup(targetGroup);
    const ctx = getFindTargetContext(targetGroup);
    const ta = ctx.ta;

    // Seed search term or Find-in-Selection scope from editor selection (when invoked from editor/menu)
    if (!widgetHadFocus && ta) {
      const selStart = ta.selectionStart || 0;
      const selEnd = ta.selectionEnd || 0;
      const selText = ta.value.slice(selStart, selEnd);
      findState.anchorOffset = selStart;

      if (selEnd > selStart) {
        if (selText.includes("\n")) {
          // Multi-line selection -> VS Code auto-activates "Find in Selection" without clobbering query!
          findState.inSelection = true;
          findState.selectionRange = computeSelectionRangeFromOffsets(ta.value, selStart, selEnd);
        } else {
          findEl.value = findState.useRegex ? escapeRegExpLiteral(selText) : selText;
          if (findState.inSelection) {
            findState.inSelection = false;
            findState.selectionRange = null;
          }
        }
      } else if (!findState.inSelection) {
        findState.selectionRange = null;
      }
    }

    w.classList.remove("hidden");
    recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });

    // VS Code focus placement: NEVER steal focus back to textarea!
    if (expandReplace === true && wasOpenInSameGroup && findEl.value.length > 0 && document.activeElement === findEl) {
      repEl.focus();
      repEl.select();
    } else {
      findEl.focus();
      findEl.select();
    }
  }

  function closeFindWidget({ focusEditor = true } = {}) {
    const w = $("findWidget");
    if (!w) return;
    recordFindHistory("history", $("findInput")?.value || "");
    const pendingSel = findState.pendingEditorSelection;
    const ctx = getFindTargetContext(findState.group);

    findState.open = false;
    findState.pendingEditorSelection = null;
    findState.matches = [];
    findState.activeIndex = -1;
    findState.regexError = "";
    findState.inSelection = false;
    findState.selectionRange = null;

    w.classList.add("hidden");
    clearFindMatchOverlays();
    drawMinimapViewport();
    drawSecondaryMinimapViewport();

    if (focusEditor && ctx && ctx.ta) {
      const savedTop = ctx.ta.scrollTop;
      const savedLeft = ctx.ta.scrollLeft;
      ctx.ta.focus({ preventScroll: true });
      // Only move editor selection to the found match if the user has NOT already clicked/typed at a custom spot in the editor!
      if (pendingSel) {
        const maxLen = ctx.ta.value.length;
        ctx.ta.setSelectionRange(
          Math.min(maxLen, pendingSel.start),
          Math.min(maxLen, pendingSel.end)
        );
      }
      ctx.ta.scrollTop = savedTop;
      ctx.ta.scrollLeft = savedLeft;
      ctx.syncScrollFn();
      if (ctx.group === "left") {
        updateCursorStatus();
        updateActiveEditorLineFast();
      } else {
        renderSecondaryCodeLayer();
      }
    }
  }

  function toggleFindReplaceDrawer(forceState = null) {
    findState.replaceOpen = typeof forceState === "boolean" ? forceState : !findState.replaceOpen;
    syncFindWidgetChrome();
    if (findState.replaceOpen) {
      if ($("findInput")?.value) {
        $("replaceInput")?.focus();
        $("replaceInput")?.select();
      } else {
        $("findInput")?.focus();
      }
    } else {
      $("findInput")?.focus();
    }
  }

  function toggleFindOption(optName) {
    if (optName === "inSelection") {
      const ctx = getFindTargetContext();
      const ta = ctx.ta;
      if (!findState.inSelection) {
        const s = ta ? (ta.selectionStart || 0) : 0;
        const e = ta ? (ta.selectionEnd || 0) : 0;
        if (ta && e > s) {
          findState.inSelection = true;
          findState.selectionRange = computeSelectionRangeFromOffsets(ta.value, s, e);
        } else if (ta) {
          // Use current active match line or caret line if nothing is selected
          const anchor = findState.matches[findState.activeIndex]?.start ?? s;
          findState.inSelection = true;
          findState.selectionRange = computeSelectionRangeFromOffsets(ta.value, anchor, anchor);
        }
      } else {
        findState.inSelection = false;
        findState.selectionRange = null;
      }
    } else if (optName in findState) {
      findState[optName] = !findState[optName];
    }

    syncFindWidgetChrome();
    if (optName !== "preserveCase") {
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
    }
  }

  function recomputeFindMatches(opts = {}) {
    const pickMode = opts.pickMode || "fromAnchor"; // "fromAnchor" | "keepNearest" | "explicitIndex"
    const reveal = Boolean(opts.reveal);
    const fromFindUI = Boolean(opts.fromFindUI);
    const ctx = getFindTargetContext();
    const ta = ctx.ta;
    const q = $("findInput")?.value || "";

    // When recomputing passively while the user is typing code in the editor, anchor nearest match to their live caret
    const editorHasFocus = Boolean(ta && document.activeElement === ta);
    const prevActiveStart = editorHasFocus
      ? (ta.selectionStart || 0)
      : (findState.activeIndex >= 0 && findState.matches[findState.activeIndex]
          ? findState.matches[findState.activeIndex].start
          : findState.anchorOffset);

    findState.matches = [];
    findState.regexError = "";

    if (!ta || !q) {
      findState.activeIndex = -1;
      syncFindWidgetChrome();
      renderFindMatchOverlay();
      ctx.drawMinimapFn();
      return;
    }

    let re;
    try {
      const pattern = findState.useRegex ? q : escapeRegExpLiteral(q);
      const flags = findState.matchCase ? "gm" : "gim";
      re = new RegExp(pattern, flags);
    } catch (err) {
      findState.regexError = err?.message || "無効な正規表現です";
      findState.activeIndex = -1;
      syncFindWidgetChrome();
      renderFindMatchOverlay();
      ctx.drawMinimapFn();
      return;
    }

    const src = ta.value || "";
    let rangeStart = 0;
    let rangeEnd = src.length;
    if (findState.inSelection && findState.selectionRange) {
      rangeStart = Math.max(0, Math.min(src.length, findState.selectionRange.startOffset));
      rangeEnd = Math.max(rangeStart, Math.min(src.length, findState.selectionRange.endOffset));
    }

    // Precompute line start offsets once in O(N) for fast line/column mapping
    const lineStarts = [0];
    for (let i = 0; i < src.length; i++) {
      if (src.charCodeAt(i) === 10) lineStarts.push(i + 1);
    }
    let linePtr = 0;
    const offsetToLC = (off) => {
      while (linePtr + 1 < lineStarts.length && lineStarts[linePtr + 1] <= off) linePtr++;
      return { line: linePtr + 1, col: off - lineStarts[linePtr] + 1 };
    };

    re.lastIndex = rangeStart;
    let m;
    while ((m = re.exec(src)) !== null) {
      const mStart = m.index;
      const mText = m[0];
      const mEnd = mStart + mText.length;

      if (mStart > rangeEnd || mEnd > rangeEnd) {
        if (mStart > rangeEnd) break;
        if (mText.length === 0) {
          re.lastIndex++;
          continue;
        }
        re.lastIndex = mStart + 1;
        continue;
      }

      if (mText.length === 0) {
        // Prevent infinite loops on zero-length regex assertions (^, $, a*)
        if (re.lastIndex >= rangeEnd) break;
        re.lastIndex++;
        continue;
      }

      if (findState.wholeWord) {
        const beforeCh = mStart > 0 ? src[mStart - 1] : "";
        const afterCh = mEnd < src.length ? src[mEnd] : "";
        const firstCh = mText[0];
        const lastCh = mText[mText.length - 1];
        const leftBoundary = !(isFindWordChar(beforeCh) && isFindWordChar(firstCh));
        const rightBoundary = !(isFindWordChar(lastCh) && isFindWordChar(afterCh));
        if (!leftBoundary || !rightBoundary) {
          continue;
        }
      }

      const lc = offsetToLC(mStart);
      findState.matches.push({
        start: mStart,
        end: mEnd,
        line: lc.line,
        col: lc.col,
        text: mText,
        captures: m.length > 1 ? Array.from(m).slice(1) : null,
      });
      if (findState.matches.length >= MAX_FIND_MATCHES) break;
    }

    if (findState.matches.length === 0) {
      findState.activeIndex = -1;
    } else if (pickMode === "explicitIndex" && typeof opts.explicitIndex === "number") {
      findState.activeIndex = Math.max(0, Math.min(findState.matches.length - 1, opts.explicitIndex));
    } else {
      const refOffset = pickMode === "keepNearest" ? prevActiveStart : findState.anchorOffset;
      let idx = findState.matches.findIndex((item) => item.start >= refOffset);
      if (idx < 0) idx = 0;
      findState.activeIndex = idx;
    }

    syncFindWidgetChrome();
    renderFindMatchOverlay();
    ctx.drawMinimapFn();

    const activeMatch = findState.matches[findState.activeIndex] || null;
    if (activeMatch && fromFindUI) {
      findState.pendingEditorSelection = { start: activeMatch.start, end: activeMatch.end };
    }
    if (activeMatch && reveal) {
      revealFindMatchInViewport(activeMatch, ctx);
    }
    // CRITICAL: Never mutate textarea native selection inside passive match recomputation!
  }

  function renderFindMatchOverlay() {
    const ctx = getFindTargetContext();
    const otherOverlay = ctx.group === "left" ? secFindOverlay : findOverlay;
    if (otherOverlay && otherOverlay.innerHTML !== "") otherOverlay.innerHTML = "";
    const overlayEl = ctx.overlayEl;
    if (!overlayEl || !ctx.ta) return;

    if (!findState.open || (findState.matches.length === 0 && !findState.inSelection)) {
      if (overlayEl.innerHTML !== "") overlayEl.innerHTML = "";
      return;
    }

    const src = ctx.ta.value || "";
    const lines = src.split("\n");
    const selRange = findState.inSelection ? findState.selectionRange : null;

    // Group matches by 1-based line number (handles single-line and multi-line matches cleanly)
    const byLine = new Map();
    if (findState.matches.length > 0) {
      const lineOffsets = new Array(lines.length);
      let acc = 0;
      for (let i = 0; i < lines.length; i++) {
        lineOffsets[i] = acc;
        acc += lines[i].length + 1;
      }
      for (let mIdx = 0; mIdx < findState.matches.length; mIdx++) {
        const fm = findState.matches[mIdx];
        const isCur = mIdx === findState.activeIndex;
        let lnIdx = Math.max(0, fm.line - 1);
        while (lnIdx < lines.length && lineOffsets[lnIdx] < fm.end) {
          const lStart = lineOffsets[lnIdx];
          const lEnd = lStart + lines[lnIdx].length;
          const segStart = Math.max(0, fm.start - lStart);
          const segEnd = Math.min(lines[lnIdx].length, fm.end - lStart);
          if (segEnd > segStart || (lStart >= fm.start && lEnd <= fm.end && lines[lnIdx].length === 0)) {
            let list = byLine.get(lnIdx);
            if (!list) {
              list = [];
              byLine.set(lnIdx, list);
            }
            list.push({ start: segStart, end: segEnd, isCur });
          }
          if (fm.end <= lEnd) break;
          lnIdx++;
        }
      }
    }

    const htmlRows = new Array(lines.length);
    for (let i = 0; i < lines.length; i++) {
      const ln = i + 1;
      const inScope = Boolean(selRange && ln >= selRange.startLine && ln <= selRange.endLine);
      const cls = inScope ? "code-line find-sel-scope-line" : "code-line";
      const segs = byLine.get(i);
      if (!segs || segs.length === 0) {
        htmlRows[i] = `<div class="${cls}"></div>`;
        continue;
      }
      const lineText = lines[i];
      let rowHTML = "";
      let cursor = 0;
      for (const seg of segs) {
        if (seg.start > cursor) {
          rowHTML += escapeHTML(lineText.slice(cursor, seg.start));
        }
        const markCls = seg.isCur ? "find-mark current" : "find-mark";
        const body = seg.end > seg.start ? escapeHTML(lineText.slice(seg.start, seg.end)) : " ";
        rowHTML += `<mark class="${markCls}">${body}</mark>`;
        cursor = Math.max(cursor, seg.end);
      }
      if (cursor < lineText.length) {
        rowHTML += escapeHTML(lineText.slice(cursor));
      }
      htmlRows[i] = `<div class="${cls}">${rowHTML}</div>`;
    }

    overlayEl.innerHTML = htmlRows.join("");
    if (state.settings.wordWrap && ctx.highlightEl) {
      const hKids = ctx.highlightEl.children;
      const oKids = overlayEl.children;
      const count = Math.min(hKids.length, oKids.length);
      for (let i = 0; i < count; i++) {
        const rowPx = hKids[i].offsetHeight;
        if (rowPx > 0) oKids[i].style.height = rowPx + "px";
      }
    }
    overlayEl.style.transform = ctx.highlightEl ? ctx.highlightEl.style.transform : "";
  }

  function revealFindMatchInViewport(match, explicitCtx = null) {
    if (!match) return;
    const ctx = explicitCtx || getFindTargetContext();
    const ta = ctx.ta;
    if (!ta) return;

    const lineH = parseInt(getComputedStyle(document.documentElement).getPropertyValue("--editor-line-height")) || 21;
    const charW = (state.settings.fontSize || 14) * 0.6;
    const widgetEl = $("findWidget");
    const widgetH = findState.open && widgetEl ? (widgetEl.offsetHeight || 40) : 0;

    const matchTop = (match.line - 1) * lineH + 10;
    const matchBottom = matchTop + lineH;
    const safeTop = ta.scrollTop + Math.max(lineH * 1.2, widgetH + 8);
    const safeBottom = ta.scrollTop + Math.max(lineH * 3, ta.clientHeight - lineH * 1.8);

    let scrolled = false;
    if (matchTop < safeTop || matchBottom > safeBottom) {
      const maxTop = Math.max(0, ta.scrollHeight - ta.clientHeight);
      ta.scrollTop = Math.max(0, Math.min(maxTop, Math.round(matchTop - ta.clientHeight * 0.38)));
      scrolled = true;
    }

    if (!state.settings.wordWrap) {
      const matchLeft = Math.max(0, (match.col - 1) * charW);
      const matchWidth = Math.max(charW * 2, Math.min(260, (match.end - match.start) * charW));
      const safeLeft = ta.scrollLeft + 24;
      const safeRight = ta.scrollLeft + Math.max(120, ta.clientWidth - 64);
      if (matchLeft < safeLeft || matchLeft + matchWidth > safeRight) {
        const maxLeft = Math.max(0, ta.scrollWidth - ta.clientWidth);
        ta.scrollLeft = Math.max(0, Math.min(maxLeft, Math.round(matchLeft - ta.clientWidth * 0.25)));
        scrolled = true;
      }
    }

    if (scrolled) {
      ctx.syncScrollFn();
    }
  }

  function stepFindMatch(delta = 1) {
    const findEl = $("findInput");
    const q = findEl?.value || "";
    if (!q) {
      toggleFindWidget(true, false);
      return;
    }
    recordFindHistory("history", q);

    if (!findState.open) {
      // F3 / Shift+F3 pressed while widget is closed: search directly in focused editor!
      const wantRight =
        state.splitOpen &&
        state.focusedEditorGroup === "right" &&
        state.secondaryMode === "file" &&
        secTextarea;
      findState.group = wantRight ? "right" : "left";
      const ctx = getFindTargetContext();
      const pos = delta >= 0 ? (ctx.ta.selectionEnd || 0) : Math.max(0, (ctx.ta.selectionStart || 0) - 1);
      findState.anchorOffset = pos;
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: false });
      if (findState.matches.length === 0) return;
      if (delta < 0) {
        let prevIdx = -1;
        for (let i = findState.matches.length - 1; i >= 0; i--) {
          if (findState.matches[i].start <= pos) { prevIdx = i; break; }
        }
        findState.activeIndex = prevIdx >= 0 ? prevIdx : findState.matches.length - 1;
      }
      const m = findState.matches[findState.activeIndex];
      ctx.ta.focus({ preventScroll: true });
      ctx.ta.setSelectionRange(m.start, m.end);
      revealFindMatchInViewport(m, ctx);
      if (ctx.group === "left") {
        updateCursorStatus();
        updateActiveEditorLineFast();
      } else {
        renderSecondaryCodeLayer();
      }
      return;
    }

    if (findState.matches.length === 0) {
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
      return;
    }

    const total = findState.matches.length;
    findState.activeIndex = ((findState.activeIndex < 0 ? 0 : findState.activeIndex) + delta + total) % total;
    const activeMatch = findState.matches[findState.activeIndex];
    findState.anchorOffset = activeMatch.start;
    findState.pendingEditorSelection = { start: activeMatch.start, end: activeMatch.end };

    syncFindWidgetChrome();
    renderFindMatchOverlay();
    const ctx = getFindTargetContext();
    ctx.drawMinimapFn();
    revealFindMatchInViewport(activeMatch, ctx);

    // Only update native textarea selection when F3 / Shift+F3 was pressed directly inside the focused editor
    if (document.activeElement === ctx.ta) {
      findState.pendingEditorSelection = null;
      ctx.ta.setSelectionRange(activeMatch.start, activeMatch.end);
      if (ctx.group === "left") {
        updateCursorStatus();
        updateActiveEditorLineFast();
      } else {
        renderSecondaryCodeLayer();
      }
    }
  }

  function applyPreserveCase(matched, replacement) {
    if (!matched || !replacement) return replacement;
    const hasLetters = /[a-zA-Z]/.test(matched);
    if (!hasLetters) return replacement;
    if (matched === matched.toUpperCase()) return replacement.toUpperCase();
    if (matched === matched.toLowerCase()) return replacement.toLowerCase();
    if (
      matched[0] === matched[0].toUpperCase() &&
      matched.slice(1) === matched.slice(1).toLowerCase()
    ) {
      return replacement[0].toUpperCase() + replacement.slice(1).toLowerCase();
    }
    return replacement;
  }

  function computeReplacementTextForMatch(rawRep, matchObj) {
    let out = rawRep;
    if (findState.useRegex) {
      out = out
        .replace(/\\n/g, "\n")
        .replace(/\\r/g, "\r")
        .replace(/\\t/g, "\t")
        .replace(/\$([$&1-9])/g, (_, tok) => {
          if (tok === "$") return "$";
          if (tok === "&") return matchObj.text;
          const idx = parseInt(tok, 10) - 1;
          return matchObj.captures && matchObj.captures[idx] !== undefined ? matchObj.captures[idx] : "";
        });
    }
    if (findState.preserveCase) {
      out = applyPreserveCase(matchObj.text, out);
    }
    return out;
  }

  function applyFindBufferMutation(ctx, nextValue) {
    ctx.ta.value = nextValue;
    if (ctx.group === "left") {
      syncEditorMutation();
    } else {
      ctx.ta.dispatchEvent(new Event("input"));
    }
  }

  function replaceCurrentFindMatch() {
    if (!findState.open) return;
    if (findState.matches.length === 0) {
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: true });
      if (findState.matches.length === 0) return;
    }
    const rawRep = $("replaceInput")?.value ?? "";
    recordFindHistory("history", $("findInput")?.value || "");
    recordFindHistory("replaceHistory", rawRep);

    const ctx = getFindTargetContext();
    const curIdx = Math.max(0, findState.activeIndex);
    const targetMatch = findState.matches[curIdx];
    if (!targetMatch || !ctx.ta) return;

    const repText = computeReplacementTextForMatch(rawRep, targetMatch);
    const src = ctx.ta.value;
    const updated = src.slice(0, targetMatch.start) + repText + src.slice(targetMatch.end);
    const deltaLen = repText.length - (targetMatch.end - targetMatch.start);

    if (findState.inSelection && findState.selectionRange) {
      findState.selectionRange.endOffset = Math.max(
        findState.selectionRange.startOffset,
        findState.selectionRange.endOffset + deltaLen
      );
    }
    findState.anchorOffset = targetMatch.start + repText.length;

    applyFindBufferMutation(ctx, updated);
    recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
  }

  function replaceAllFindMatches() {
    if (!findState.open) return;
    recomputeFindMatches({ pickMode: "fromAnchor", reveal: false });
    const count = findState.matches.length;
    if (count === 0) return;

    const rawRep = $("replaceInput")?.value ?? "";
    recordFindHistory("history", $("findInput")?.value || "");
    recordFindHistory("replaceHistory", rawRep);

    const ctx = getFindTargetContext();
    if (!ctx.ta) return;
    const src = ctx.ta.value;

    const chunks = [];
    let cursor = 0;
    let totalDelta = 0;
    for (const fm of findState.matches) {
      if (fm.start < cursor) continue;
      const repText = computeReplacementTextForMatch(rawRep, fm);
      chunks.push(src.slice(cursor, fm.start), repText);
      totalDelta += repText.length - (fm.end - fm.start);
      cursor = fm.end;
    }
    chunks.push(src.slice(cursor));
    const updated = chunks.join("");

    if (findState.inSelection && findState.selectionRange) {
      findState.selectionRange.endOffset = Math.max(
        findState.selectionRange.startOffset,
        findState.selectionRange.endOffset + totalDelta
      );
    }

    applyFindBufferMutation(ctx, updated);
    recomputeFindMatches({ pickMode: "fromAnchor", reveal: false });
    toast(`${findState.inSelection ? "選択範囲内の " : ""}${count} 件をすべて置換しました`);
  }

  async function runWorkspaceSearch() {
    const query = $("wsSearchInput").value;
    if (!query) return;
    const res = await api("/api/search", {
      body: {
        query,
        isRegex: state.wsRegex,
        caseSensitive: state.wsCaseSensitive,
        includeGlob: $("wsGlobInput").value,
      },
    });
    const matches = res.matches || [];
    const box = $("wsSearchResults");
    box.innerHTML = `<div class="dbg-sec-title">検索結果: ${matches.length} 件</div>`;
    for (const m of matches) {
      const item = document.createElement("div");
      item.className = "dbg-item";
      item.innerHTML = `<div><strong>${escapeHTML(m.file)}:${m.line}</strong></div><div style="color:var(--text-muted)">${escapeHTML(m.preview)}</div>`;
      item.onclick = () => openFile(m.file, m.line, m.column);
      box.appendChild(item);
    }
  }

  async function runWorkspaceReplaceAll() {
    const query = $("wsSearchInput").value;
    const replacement = $("wsReplaceInput").value;
    if (!query) return;
    const res = await api("/api/search/replace", {
      body: {
        query,
        replacement,
        isRegex: state.wsRegex,
        caseSensitive: state.wsCaseSensitive,
        includeGlob: $("wsGlobInput").value,
      },
    });
    await reloadWorkspaceAndOpenTabsFromDisk();
    runWorkspaceSearch();
    toast(`${res.filesChanged} ファイル内 ${res.replacements} 箇所を置換しました`);
  }

  // ==================== DIALOGS, STATUSBAR & HELPERS ====================
  function renderStatusBar() {
    const t = state.toolchain;
    const parts = [];
    if (t.gleamVersion) parts.push(t.gleamVersion);
    else parts.push("Go Native Gleam Engine");
    if (t.nodeVersion) parts.push(`Node ${t.nodeVersion}`);
    if (t.erlangVersion) parts.push(`OTP ${t.erlangVersion}`);
    $("stToolchain").textContent = parts.join(" · ");
  }

  async function promptNewFile(prefix = "src/") {
    const path = await askInputModal({
      title: "新規ファイルの作成",
      label: "作成するファイルパス (例: src/utils.gleam / data/table.csv / config/app.json):",
      defaultValue: prefix + "new_module.gleam",
    });
    if (!path) return;
    let starter = "";
    const lower = path.toLowerCase();
    if (lower.endsWith(".gleam")) {
      starter = "import gleam/io\n\npub fn hello() -> Nil {\n  io.println(\"Hello from Gleam!\")\n}\n";
    } else if (lower.endsWith(".json")) {
      starter = "{\n  \"name\": \"example\",\n  \"enabled\": true\n}\n";
    } else if (lower.endsWith(".csv")) {
      starter = "id,name,category,status\n1,sample_item,core,active\n";
    } else if (lower.endsWith(".tsv")) {
      starter = "id\tname\tstatus\n1\tsample_item\tactive\n";
    }
    const res = await api("/api/files/write", { body: { path, content: starter } });
    state.tree = res.tree;
    renderFileTree();
    openFile(res.path);
  }

  async function promptNewFolder(prefix = "src/") {
    const path = await askInputModal({
      title: "新規フォルダーの作成",
      label: "作成するフォルダーパス:",
      defaultValue: prefix + "new_folder",
    });
    if (!path) return;
    const res = await api("/api/files/mkdir", { body: { path } });
    state.tree = res.tree;
    renderFileTree();
  }

  async function promptOpenWorkspace(opts = {}) {
    // Always start folder selection from the directory where the IDE itself (gleam-ide.exe) is stored!
    const startFromIdeDir = opts.startDir || state.ideBaseDir || "";
    let pickedPath = "";

    if (!opts.useInIdeBrowser) {
      try {
        const pick = await api("/api/desktop/pick-folder", { body: { startDir: startFromIdeDir } });
        if (pick.ideBaseDir) state.ideBaseDir = pick.ideBaseDir;
        if (pick.supported) {
          if (pick.cancelled || !pick.path) return;
          pickedPath = pick.path;
        }
      } catch (_) {}
    }

    if (!pickedPath) {
      pickedPath = await openInIdeDirectoryPicker({
        title: "📂 フォルダーを開く (IDEが格納されている場所から選択)",
        buttonLabel: "フォルダーを開く",
        startDir: startFromIdeDir,
      });
    }
    if (!pickedPath) return;
    await openWorkspaceDirectory(pickedPath);
  }

  async function promptGoToLine() {
    const raw = await askInputModal({
      title: "指定行へ移動 (Ctrl+G)",
      label: "ジャンプ先の行番号を入力:",
      defaultValue: String(getCursorLineCol().line),
    });
    const ln = parseInt(raw || "", 10);
    if (ln > 0) jumpToLineCol(ln, 1);
  }

  async function refreshFileTree() {
    const res = await api(`/api/files/tree?includeBuild=${state.settings.includeBuild}`);
    state.tree = res.tree;
    state.git = res.git;
    renderFileTree();
    renderGitPanel();
  }

  function cycleTheme() {
    const order = ["vscode-dark", "one-dark", "catppuccin", "lucy-dark", "github-light"];
    const idx = order.indexOf(state.settings.theme);
    const next = order[(idx < 0 ? 0 : idx + 1) % order.length];
    state.settings.theme = next;
    applySettingsToDOM();
    renderEditorLayer();
    api("/api/settings", { body: state.settings }).catch(() => {});
  }

  function openSettingsModal() {
    const s = state.settings;
    $("setTheme").value = s.theme || "vscode-dark";
    $("setFontSize").value = s.fontSize || 14;
    $("setFormatOnSave").checked = s.formatOnSave !== false;
    $("setAutoSave").checked = Boolean(s.autoSave);
    $("setMinimap").checked = s.minimap !== false;
    if ($("setWordWrap")) $("setWordWrap").checked = Boolean(s.wordWrap);
    $("setIncludeBuild").checked = Boolean(s.includeBuild);
    $("setGleamPath").value = s.customPaths?.gleamPath || "";
    $("setErlPath").value = s.customPaths?.erlangPath || "";
    $("setNodePath").value = s.customPaths?.nodePath || "";
    $("settingsModal").classList.remove("hidden");
  }

  function activateSidebar(panelName, allowToggleCollapse = false) {
    const sidebar = $("leftSidebar");
    const curBtn = document.querySelector(`.act-btn[data-panel="${panelName}"]`);
    const alreadyActive = curBtn && curBtn.classList.contains("active") && !sidebar.classList.contains("collapsed");

    if (allowToggleCollapse && alreadyActive) {
      sidebar.classList.add("collapsed");
      curBtn.classList.remove("active");
      syncLayoutButtonsUI();
      renderTabs();
      return;
    }

    state.editorAreaMaximized = false;
    sidebar.classList.remove("collapsed");
    document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === panelName));
    document.querySelectorAll(".side-panel").forEach((p) => p.classList.toggle("active", p.id === `panel-${panelName}`));
    syncLayoutButtonsUI();
    renderTabs();
  }

  function toggleRightInspector() {
    const pane = $("inspectorPane");
    const hidden = pane.classList.toggle("hidden");
    if (!hidden) state.editorAreaMaximized = false;
    syncLayoutButtonsUI();
    renderTabs();
  }

  // ==================== AUTHENTIC VS CODE POINTER-CAPTURE SASH & RESIZER ENGINE ====================
  function bindPointerSash(sashEl, { getAxis = () => "col", onStart, onDrag, onEnd, onDoubleClick }) {
    if (!sashEl) return;
    let activePointerId = null;

    sashEl.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      activePointerId = e.pointerId;
      try {
        sashEl.setPointerCapture(e.pointerId);
      } catch (_) {}
      const axis = getAxis();
      sashEl.classList.add("dragging");
      document.body.classList.add(axis === "row" ? "is-resizing-row" : "is-resizing-col");
      if (onStart) onStart(e);
    });

    sashEl.addEventListener("pointermove", (e) => {
      if (activePointerId === null || e.pointerId !== activePointerId) return;
      if (onDrag) onDrag(e);
    });

    const finishDrag = (e) => {
      if (activePointerId === null) return;
      if (e && e.pointerId !== undefined && e.pointerId !== activePointerId) return;
      try {
        sashEl.releasePointerCapture(activePointerId);
      } catch (_) {}
      activePointerId = null;
      sashEl.classList.remove("dragging");
      document.body.classList.remove("is-resizing-col", "is-resizing-row");
      if (onEnd) onEnd(e);
    };

    sashEl.addEventListener("pointerup", finishDrag);
    sashEl.addEventListener("pointercancel", finishDrag);
    if (onDoubleClick) {
      sashEl.addEventListener("dblclick", (e) => {
        e.preventDefault();
        onDoubleClick(e);
      });
    }
  }

  function clampPanelsToViewport() {
    const leftSidebar = $("leftSidebar");
    const rightInspector = $("inspectorPane");
    const bottomPanel = $("bottomPanel");
    const winW = Math.max(480, window.innerWidth || 1200);
    const winH = Math.max(360, window.innerHeight || 800);
    const activityBarW = 46;
    const minEditorW = 240;

    const leftOpen = leftSidebar && !leftSidebar.classList.contains("collapsed");
    const rightOpen = rightInspector && !rightInspector.classList.contains("hidden");
    let leftW = leftOpen ? leftSidebar.getBoundingClientRect().width : 0;
    let rightW = rightOpen ? rightInspector.getBoundingClientRect().width : 0;

    const availableSideBudget = Math.max(220, winW - activityBarW - minEditorW);
    if (leftOpen && rightOpen && leftW + rightW > availableSideBudget) {
      const scale = availableSideBudget / Math.max(1, leftW + rightW);
      leftW = Math.max(140, Math.floor(leftW * scale));
      rightW = Math.max(180, Math.floor(availableSideBudget - leftW));
      leftSidebar.style.width = leftW + "px";
      rightInspector.style.width = rightW + "px";
    } else {
      if (leftOpen && leftW > winW * 0.72) {
        leftSidebar.style.width = Math.max(140, Math.floor(winW * 0.72)) + "px";
      }
      if (rightOpen && rightW > winW * 0.68) {
        rightInspector.style.width = Math.max(180, Math.floor(winW * 0.68)) + "px";
      }
    }

    if (bottomPanel && !bottomPanel.classList.contains("hidden") && !bottomPanel.classList.contains("maximized")) {
      const curH = bottomPanel.getBoundingClientRect().height;
      const maxH = Math.max(110, Math.floor(winH * 0.74));
      if (curH > maxH) {
        bottomPanel.style.height = maxH + "px";
      }
    }
  }

  function initPanelResizers() {
    const leftSidebar = $("leftSidebar");
    const leftResizer = $("leftSidebarResizer");
    const rightInspector = $("inspectorPane");
    const rightResizer = $("rightInspectorResizer");
    const bottomPanel = $("bottomPanel");
    const bottomResizer = $("bottomPanelResizer");
    const splitResizer = $("splitEditorResizer");

    // Restore persisted dimensions
    const savedLeft = parseInt(localStorage.getItem("gleam_ide_left_w") || "", 10);
    if (savedLeft >= 140 && savedLeft <= window.innerWidth * 0.72) {
      leftSidebar.style.width = savedLeft + "px";
    }
    const savedRight = parseInt(localStorage.getItem("gleam_ide_right_w") || "", 10);
    if (savedRight >= 180 && savedRight <= window.innerWidth * 0.68) {
      rightInspector.style.width = savedRight + "px";
    }
    const savedBottom = parseInt(localStorage.getItem("gleam_ide_bottom_h") || "", 10);
    if (savedBottom >= 90 && savedBottom <= window.innerHeight * 0.75) {
      bottomPanel.style.height = savedBottom + "px";
    }
    clampPanelsToViewport();
    window.addEventListener("resize", clampPanelsToViewport);

    // 1. Left Primary Sidebar Sash (supports live snap-collapse < 80px AND drag-from-collapsed-edge to reopen!)
    let leftStartX = 0;
    let leftStartW = 0;
    bindPointerSash(leftResizer, {
      getAxis: () => "col",
      onStart: (e) => {
        leftStartX = e.clientX;
        leftStartW = leftSidebar.classList.contains("collapsed") ? 0 : leftSidebar.getBoundingClientRect().width;
      },
      onDrag: (ev) => {
        const rawW = leftStartW + (ev.clientX - leftStartX);
        if (rawW < 80) {
          if (!leftSidebar.classList.contains("collapsed")) {
            leftSidebar.classList.add("collapsed");
            document.querySelectorAll(".act-btn").forEach((b) => b.classList.remove("active"));
            syncLayoutButtonsUI();
          }
          return;
        }
        if (leftSidebar.classList.contains("collapsed")) {
          leftSidebar.classList.remove("collapsed");
          state.editorAreaMaximized = false;
          const activePanel = document.querySelector(".side-panel.active")?.id?.replace(/^panel-/, "") || "explorer";
          document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === activePanel));
          syncLayoutButtonsUI();
        }
        const rightW = !rightInspector.classList.contains("hidden") ? rightInspector.getBoundingClientRect().width : 0;
        const maxW = Math.max(160, Math.min(Math.floor(window.innerWidth * 0.72), window.innerWidth - 46 - rightW - 220));
        const clamped = Math.max(140, Math.min(maxW, rawW));
        leftSidebar.style.width = Math.round(clamped) + "px";
        localStorage.setItem("gleam_ide_left_w", String(Math.round(clamped)));
      },
      onEnd: () => syncLayoutButtonsUI(),
      onDoubleClick: () => {
        leftSidebar.classList.remove("collapsed");
        state.editorAreaMaximized = false;
        leftSidebar.style.width = "272px";
        localStorage.setItem("gleam_ide_left_w", "272");
        const activePanel = document.querySelector(".side-panel.active")?.id?.replace(/^panel-/, "") || "explorer";
        document.querySelectorAll(".act-btn").forEach((b) => b.classList.toggle("active", b.dataset.panel === activePanel));
        syncLayoutButtonsUI();
      },
    });

    // 2. Right Target Inspector Sash (supports live snap-collapse < 95px AND drag-from-right-edge to reopen!)
    let rightStartX = 0;
    let rightStartW = 0;
    bindPointerSash(rightResizer, {
      getAxis: () => "col",
      onStart: (e) => {
        rightStartX = e.clientX;
        rightStartW = rightInspector.classList.contains("hidden") ? 0 : rightInspector.getBoundingClientRect().width;
      },
      onDrag: (ev) => {
        const rawW = rightStartW - (ev.clientX - rightStartX);
        if (rawW < 95) {
          if (!rightInspector.classList.contains("hidden")) {
            rightInspector.classList.add("hidden");
            syncLayoutButtonsUI();
          }
          return;
        }
        if (rightInspector.classList.contains("hidden")) {
          rightInspector.classList.remove("hidden");
          state.editorAreaMaximized = false;
          syncLayoutButtonsUI();
        }
        const leftW = !leftSidebar.classList.contains("collapsed") ? leftSidebar.getBoundingClientRect().width : 0;
        const maxW = Math.max(190, Math.min(Math.floor(window.innerWidth * 0.68), window.innerWidth - 46 - leftW - 220));
        const clamped = Math.max(180, Math.min(maxW, rawW));
        rightInspector.style.width = Math.round(clamped) + "px";
        localStorage.setItem("gleam_ide_right_w", String(Math.round(clamped)));
      },
      onEnd: () => syncLayoutButtonsUI(),
      onDoubleClick: () => {
        rightInspector.classList.remove("hidden");
        state.editorAreaMaximized = false;
        rightInspector.style.width = "345px";
        localStorage.setItem("gleam_ide_right_w", "345");
        syncLayoutButtonsUI();
      },
    });

    // 3. Bottom Panel Sash (supports live snap-collapse < 56px AND drag-from-bottom-edge to reopen!)
    let botStartY = 0;
    let botStartH = 0;
    bindPointerSash(bottomResizer, {
      getAxis: () => "row",
      onStart: (e) => {
        bottomPanel.classList.remove("maximized");
        botStartY = e.clientY;
        botStartH = bottomPanel.classList.contains("hidden") ? 0 : bottomPanel.getBoundingClientRect().height;
      },
      onDrag: (ev) => {
        const rawH = botStartH - (ev.clientY - botStartY);
        if (rawH < 56) {
          if (!bottomPanel.classList.contains("hidden")) {
            bottomPanel.classList.add("hidden");
            syncLayoutButtonsUI();
          }
          return;
        }
        if (bottomPanel.classList.contains("hidden")) {
          bottomPanel.classList.remove("hidden");
          state.editorAreaMaximized = false;
          syncLayoutButtonsUI();
        }
        const maxH = Math.max(120, Math.min(Math.floor(window.innerHeight * 0.78), window.innerHeight - 170));
        const clamped = Math.max(90, Math.min(maxH, rawH));
        bottomPanel.style.height = Math.round(clamped) + "px";
        localStorage.setItem("gleam_ide_bottom_h", String(Math.round(clamped)));
      },
      onEnd: () => syncLayoutButtonsUI(),
      onDoubleClick: () => {
        bottomPanel.classList.remove("hidden", "maximized");
        state.editorAreaMaximized = false;
        bottomPanel.style.height = "235px";
        localStorage.setItem("gleam_ide_bottom_h", "235");
        syncLayoutButtonsUI();
      },
    });

    // 4. Split Editor Group Sash (automatically handles Left/Right horizontal AND Top/Bottom vertical split!)
    bindPointerSash(splitResizer, {
      getAxis: () => (state.splitOrientation === "vertical" ? "row" : "col"),
      onStart: () => {
        state.maximizedGroup = "";
      },
      onDrag: (ev) => {
        const splitBox = $("editorsSplit");
        if (!splitBox) return;
        const rect = splitBox.getBoundingClientRect();
        const rawRatio = state.splitOrientation === "vertical"
          ? (ev.clientY - rect.top) / Math.max(1, rect.height)
          : (ev.clientX - rect.left) / Math.max(1, rect.width);
        const clampedRatio = Math.max(0.15, Math.min(0.85, rawRatio));
        state.splitRatio = Math.round(clampedRatio * 1000) / 1000;
        localStorage.setItem("gleam_ide_split_ratio", String(state.splitRatio));
        applyEditorsSplitLayout();
      },
      onDoubleClick: () => resetSplitRatio(),
    });

    // Keep Primary & Secondary Minimap Canvas pixel heights synced whenever panels resize
    if (typeof ResizeObserver !== "undefined") {
      const roPrimary = new ResizeObserver(() => {
        const h = $("primaryEditorPane")?.clientHeight || 0;
        if (h > 40 && minimap.height !== h) {
          minimap.height = h;
          minimapStaticDirty = true;
          syncEditorScroll();
        }
      });
      if ($("primaryEditorPane")) roPrimary.observe($("primaryEditorPane"));

      if (secMinimap && $("secondaryCodePane")) {
        const roSecondary = new ResizeObserver(() => {
          const h = $("secondaryCodePane")?.clientHeight || 0;
          if (h > 40 && secMinimap.height !== h) {
            secMinimap.height = h;
            secMinimapStaticDirty = true;
            syncSecondaryEditorScroll();
          }
        });
        roSecondary.observe($("secondaryCodePane"));
      }
    }
  }

  function activateBottomTab(tabName) {
    const norm = tabName === "debug-console" ? "debugconsole" : tabName;
    state.editorAreaMaximized = false;
    $("bottomPanel").classList.remove("hidden");
    document.querySelectorAll(".bot-tab").forEach((b) => b.classList.toggle("active", b.dataset.btab === norm));
    document.querySelectorAll(".bot-pane").forEach((p) => p.classList.toggle("active", p.id === `bpane-${norm}`));
    syncLayoutButtonsUI();
    renderTabs();
  }

  // ==================== WIRE UI EVENTS & GLOBAL KEYBINDINGS ====================
  function bindEvents() {
    // Target Mode Switcher
    $("btnModeBeam").onclick = () => switchTargetMode("erlang");
    $("btnModeJS").onclick = () => switchTargetMode("javascript");
    $("jsRuntimeSelect").onchange = () => switchTargetMode("javascript", $("jsRuntimeSelect").value, $("chkTsDecls").checked);
    $("chkTsDecls").onchange = () => switchTargetMode("javascript", $("jsRuntimeSelect").value, $("chkTsDecls").checked);
    $("stTargetMode").onclick = () => switchTargetMode(state.config.target === "javascript" ? "erlang" : "javascript");

    // Top Action Buttons, Command Center & Layout Toggles
    $("btnRun").onclick = () => runProject();
    $("btnDebug").onclick = () => startDebugging();
    $("btnBuild").onclick = () => buildProject();
    $("btnTest").onclick = () => runTests("", false);
    $("btnFormat").onclick = () => formatActiveDocument();
    $("btnPalette").onclick = () => openPalette("commands");
    $("btnSettings").onclick = () => openSettingsModal();
    $("brandLogoBtn").onclick = () => openInfoModal("about");
    $("btnCommandCenter").onclick = () => openPalette("files");
    $("btnNavBack").onclick = () => navigateHistoryStep(-1);
    $("btnNavForward").onclick = () => navigateHistoryStep(1);
    $("btnLayoutLeft").onclick = () => toggleLeftSidebar();
    $("btnLayoutBottom").onclick = () => toggleBottomPanel();
    $("btnLayoutRight").onclick = () => toggleRightInspector();
    const btnCustomizeLayout = $("btnCustomizeLayout");
    if (btnCustomizeLayout) {
      btnCustomizeLayout.onclick = () => openCustomizeLayoutMenu(btnCustomizeLayout);
    }
    $("btnWorkspaceFolderPill").onclick = () => promptOpenWorkspace();
    $("btnBrowseIdeFolders").onclick = () => promptOpenWorkspace({ useInIdeBrowser: true });

    // Initialize Authentic VS Code 9-Menu Bar
    initVSCodeMenubar();

    window.addEventListener("mousedown", (e) => {
      if (!e.target.closest("#menubar")) {
        closeAllTopMenus();
      }
      if (!e.target.closest("#contextMenu")) {
        $("contextMenu").classList.add("hidden");
      }
    });

    // Activity Bar & Tabs
    document.querySelectorAll(".act-btn").forEach((btn) => {
      btn.onclick = () => activateSidebar(btn.dataset.panel, true);
    });
    document.querySelectorAll(".bot-tab").forEach((btn) => {
      btn.onclick = () => activateBottomTab(btn.dataset.btab);
    });
    document.querySelectorAll(".insp-tab").forEach((btn) => {
      btn.onclick = () => {
        document.querySelectorAll(".insp-tab").forEach((t) => t.classList.toggle("active", t === btn));
        document.querySelectorAll(".insp-pane").forEach((p) => p.classList.toggle("active", p.id === `ipane-${btn.dataset.itab}`));
        if (btn.dataset.itab === "dts" || btn.dataset.itab === "compiled") {
          renderCompiledInspector();
        }
      };
    });

    // Track last focused input/textarea so OS / IME popup focus transitions never strand focus on document.body
    document.addEventListener("focusin", (e) => {
      const el = e.target;
      if (el && (el.tagName === "TEXTAREA" || el.tagName === "INPUT")) {
        lastFocusedInputEl = el;
      }
    });
    window.addEventListener("focus", () => {
      if (
        document.activeElement === document.body &&
        lastFocusedInputEl &&
        lastFocusedInputEl.isConnected &&
        !lastFocusedInputEl.disabled &&
        lastFocusedInputEl.offsetParent !== null
      ) {
        lastFocusedInputEl.focus({ preventScroll: true });
      }
    });

    // Explorer Toolbar
    $("btnNewFile").onclick = () => promptNewFile("src/");
    $("btnNewFolder").onclick = () => promptNewFolder("src/");
    $("btnRefreshTree").onclick = () => refreshFileTree();
    $("btnToggleBuildFiles").onclick = () => {
      state.settings.includeBuild = !state.settings.includeBuild;
      refreshFileTree();
      toast(state.settings.includeBuild ? "build/ 生成物を表示しています" : "build/ ディレクトリを非表示にしました");
    };

    // Split, Orientation, Maximize & Inspector
    $("btnSplitEditor").onclick = () => toggleSplitEditorView();
    $("btnSplitEditor").addEventListener("contextmenu", (e) => {
      e.preventDefault();
      e.stopPropagation();
      const r = $("btnSplitEditor").getBoundingClientRect();
      showVSCodeContextMenu(r.left, r.bottom + 4, [
        { label: "◫ 右側に分割 (左右2画面)", kb: "Ctrl+\\", run: () => splitEditorInDirection("right") },
        { label: "⊟ 下側に分割 (上下2画面)", run: () => splitEditorInDirection("down") },
        { sep: true },
        { label: "分割方向を切り替え (左右 ⇄ 上下)", kb: "Alt+Shift+0", disabled: !state.splitOpen, run: () => toggleSplitOrientation() },
        { label: "分割比率を 50:50 にリセット", disabled: !state.splitOpen, run: () => resetSplitRatio() },
      ]);
    });
    const btnSplitOrientation = $("btnSplitOrientation");
    if (btnSplitOrientation) btnSplitOrientation.onclick = () => toggleSplitOrientation();
    const btnSecSplitOrientation = $("btnSecSplitOrientation");
    if (btnSecSplitOrientation) btnSecSplitOrientation.onclick = () => toggleSplitOrientation();
    const btnMaximizeEditor = $("btnMaximizeEditor");
    if (btnMaximizeEditor) btnMaximizeEditor.onclick = () => toggleMaximizeEditorArea("left");
    const btnMaximizeSecondaryGroup = $("btnMaximizeSecondaryGroup");
    if (btnMaximizeSecondaryGroup) btnMaximizeSecondaryGroup.onclick = () => toggleMaximizeEditorArea("right");
    const btnSyncScrollToggle = $("btnSyncScrollToggle");
    if (btnSyncScrollToggle) btnSyncScrollToggle.onclick = () => toggleSyncSplitScroll();
    const btnSwapLR = $("btnSwapLeftRight");
    if (btnSwapLR) btnSwapLR.onclick = () => swapLeftAndRightEditors();
    const btnSwapSplitPanes = $("btnSwapSplitPanes");
    if (btnSwapSplitPanes) btnSwapSplitPanes.onclick = () => swapLeftAndRightEditors();
    $("btnCloseSplit").onclick = () => {
      state.splitOpen = false;
      state.maximizedGroup = "";
      setFocusedEditorGroup("left");
      renderTabs();
      renderSecondarySplit();
    };
    initSplitEditorDragAndDrop();
    $("btnToggleInspector").onclick = () => toggleRightInspector();
    $("btnPeekOtherTarget").onclick = () => {
      state.peekOtherTarget = !state.peekOtherTarget;
      renderCompiledInspector();
    };
    $("btnCopyCompiled").onclick = () => {
      navigator.clipboard?.writeText($("compiledCodeView").textContent || "");
      toast("変換コードをクリップボードにコピーしました");
    };

    // Search & Replace
    $("wsCaseBtn").onclick = () => {
      state.wsCaseSensitive = !state.wsCaseSensitive;
      $("wsCaseBtn").classList.toggle("active", state.wsCaseSensitive);
    };
    $("wsRegexBtn").onclick = () => {
      state.wsRegex = !state.wsRegex;
      $("wsRegexBtn").classList.toggle("active", state.wsRegex);
    };
    $("btnWsSearch").onclick = () => runWorkspaceSearch();
    $("wsSearchInput").onkeydown = (e) => { if (e.key === "Enter") runWorkspaceSearch(); };
    $("btnWsReplaceAll").onclick = () => runWorkspaceReplaceAll();
    $("btnGitRefresh").onclick = () => refreshGitAndWorkspace({ reloadHistory: true });
    const btnOpenGitCenter = $("btnOpenGitCenter");
    if (btnOpenGitCenter) btnOpenGitCenter.onclick = () => openGitCenter("history");

    // Ensure Shift+Wheel scrolls wide diff tables horizontally while vertical Wheel always scrolls Git panes smoothly
    const routeGitWheel = (e) => {
      let dy = e.deltaY;
      let dx = e.deltaX;
      if (e.deltaMode === 1) {
        dy *= 24;
        dx *= 24;
      } else if (e.deltaMode === 2) {
        dy *= 320;
        dx *= 320;
      }

      if (e.shiftKey && dy !== 0 && dx === 0) {
        const horizWrap = e.target.closest(".git-diff-table-wrap, .git-graph-scroll");
        if (horizWrap && horizWrap.scrollWidth > horizWrap.clientWidth) {
          e.preventDefault();
          horizWrap.scrollLeft += dy;
          return;
        }
      }
      // Normal vertical wheel uses Edge WebView2's native 120fps GPU compositor smooth scrolling!
    };
    $("gitCenterView")?.addEventListener("wheel", routeGitWheel, { passive: false });
    $("gitPanelBody")?.addEventListener("wheel", routeGitWheel, { passive: false });

    // Debugger Controls
    $("btnDbgStart").onclick = () => startDebugging();
    $("btnDbgContinue").onclick = () => debugStep("continue");
    $("btnDbgStepOver").onclick = () => debugStep("step_over");
    $("btnDbgStepInto").onclick = () => debugStep("step_into");
    $("btnDbgStepOut").onclick = () => debugStep("step_out");
    $("btnDbgStop").onclick = () => debugStep("stop");
    $("btnAddWatch").onclick = () => {
      const expr = $("watchExprInput").value.trim();
      if (!expr) return;
      state.watches.push(expr);
      $("watchExprInput").value = "";
      refreshWatches();
    };
    $("btnDebugEval").onclick = async () => {
      const expr = $("debugEvalInput").value.trim();
      if (!expr || !state.debugSession) return;
      $("debugEvalInput").value = "";
      const r = await api("/api/debug/eval", {
        body: { sessionId: state.debugSession.sessionId, expression: expr },
      });
      $("debugConsoleLog").textContent += `debug> ${expr}\n  => ${r.error ? "Error: " + r.error : r.value + " : " + r.type}\n`;
    };
    $("debugEvalInput").onkeydown = (e) => { if (e.key === "Enter") $("btnDebugEval").click(); };

    // Test Runner
    $("btnRunAllTests").onclick = () => runTests("", false);
    $("btnCompareTargetTests").onclick = () => runTests("", true);
    $("testFilterInput").oninput = () => renderTestsList();

    // Packages
    $("pkgSearchInput").oninput = () => renderCatalogPackages();
    const btnSyncHexPackages = $("btnSyncHexPackages");
    if (btnSyncHexPackages) {
      btnSyncHexPackages.onclick = () => syncExternalPackages({ upgradeLatest: true, silent: false });
    }
    const btnOpenGleamToml = $("btnOpenGleamToml");
    if (btnOpenGleamToml) btnOpenGleamToml.onclick = () => openFile("gleam.toml");
    document.querySelectorAll("[data-pkg-filter]").forEach((btn) => {
      btn.onclick = () => {
        state.pkgFilter = btn.dataset.pkgFilter;
        document.querySelectorAll("[data-pkg-filter]").forEach((b) => b.classList.toggle("active", b === btn));
        renderCatalogPackages();
      };
    });

    // Bottom Console, REPL & Terminal
    $("btnClearConsole").onclick = () => {
      $("outputConsole").textContent = "";
      $("termHistory").textContent = "";
      $("debugConsoleLog").textContent = "";
    };
    $("btnToggleBottomSize").onclick = () => $("bottomPanel").classList.toggle("maximized");
    $("btnEvalRepl").onclick = () => evalRepl();
    $("btnResetRepl").onclick = async () => {
      await api("/api/repl/eval", { body: { reset: true } });
      $("replHistory").innerHTML = "";
      toast("Gleam REPL セッションをリセットしました");
    };
    $("replInput").onkeydown = (e) => {
      if (e.key === "Enter") evalRepl();
      else if (e.key === "ArrowUp" && state.replCmdHistory.length > 0) {
        state.replHistIdx = Math.max(0, state.replHistIdx - 1);
        $("replInput").value = state.replCmdHistory[state.replHistIdx] || "";
      }
    };
    $("btnExecTerm").onclick = () => execTerminal();
    $("termInput").onkeydown = (e) => {
      if (e.key === "Enter") execTerminal();
      else if (e.key === "ArrowUp" && state.termCmdHistory.length > 0) {
        state.termHistIdx = Math.max(0, state.termHistIdx - 1);
        $("termInput").value = state.termCmdHistory[state.termHistIdx] || "";
      }
    };

    // Authentic VS Code Find & Replace Widget Bindings (IME-safe, zero focus stealing!)
    const findInputEl = $("findInput");
    const repInputEl = $("replaceInput");

    findInputEl.addEventListener("compositionstart", () => {
      findState.isComposing = true;
    });
    findInputEl.addEventListener("compositionend", () => {
      findState.isComposing = false;
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
    });
    findInputEl.addEventListener("input", (e) => {
      if (e.isComposing || findState.isComposing) return;
      recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
    });
    findInputEl.addEventListener("keydown", (e) => {
      if (e.isComposing || findState.isComposing) return;
      if (e.key === "Enter" && !e.altKey && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        stepFindMatch(e.shiftKey ? -1 : 1);
        return;
      }
      if (e.key === "Enter" && e.altKey && !e.ctrlKey && !e.metaKey) {
        e.preventDefault();
        closeFindWidget({ focusEditor: true });
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        closeFindWidget({ focusEditor: true });
        return;
      }
      if ((e.key === "ArrowUp" || e.key === "ArrowDown") && findState.history.length > 0) {
        e.preventDefault();
        const dir = e.key === "ArrowUp" ? -1 : 1;
        const maxIdx = findState.history.length;
        let nextIdx = (findState.historyIdx < 0 ? maxIdx : findState.historyIdx) + dir;
        nextIdx = Math.max(0, Math.min(maxIdx, nextIdx));
        findState.historyIdx = nextIdx;
        if (nextIdx < findState.history.length) {
          findInputEl.value = findState.history[nextIdx];
          findInputEl.select();
          recomputeFindMatches({ pickMode: "fromAnchor", reveal: true, fromFindUI: true });
        }
      }
    });

    repInputEl.addEventListener("keydown", (e) => {
      if (e.isComposing) return;
      if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && e.altKey) {
        e.preventDefault();
        replaceAllFindMatches();
        return;
      }
      if (e.key === "Enter" && !e.ctrlKey && !e.metaKey && !e.altKey && !e.shiftKey) {
        e.preventDefault();
        replaceCurrentFindMatch();
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        closeFindWidget({ focusEditor: true });
        return;
      }
      if ((e.key === "ArrowUp" || e.key === "ArrowDown") && findState.replaceHistory.length > 0) {
        e.preventDefault();
        const dir = e.key === "ArrowUp" ? -1 : 1;
        const maxIdx = findState.replaceHistory.length;
        let nextIdx = (findState.replaceHistoryIdx < 0 ? maxIdx : findState.replaceHistoryIdx) + dir;
        nextIdx = Math.max(0, Math.min(maxIdx, nextIdx));
        findState.replaceHistoryIdx = nextIdx;
        if (nextIdx < findState.replaceHistory.length) {
          repInputEl.value = findState.replaceHistory[nextIdx];
          repInputEl.select();
        }
      }
    });

    $("findWidget").addEventListener("keydown", (e) => {
      if (e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
        const k = (e.key || "").toLowerCase();
        if (k === "c") { e.preventDefault(); toggleFindOption("matchCase"); return; }
        if (k === "w") { e.preventDefault(); toggleFindOption("wholeWord"); return; }
        if (k === "r") { e.preventDefault(); toggleFindOption("useRegex"); return; }
        if (k === "l") { e.preventDefault(); toggleFindOption("inSelection"); return; }
        if (k === "p" && findState.replaceOpen) { e.preventDefault(); toggleFindOption("preserveCase"); return; }
      }
      if ((e.ctrlKey || e.metaKey) && e.altKey && e.key === "Enter") {
        e.preventDefault();
        replaceAllFindMatches();
        return;
      }
      if (e.key === "Escape") {
        e.preventDefault();
        e.stopPropagation();
        closeFindWidget({ focusEditor: true });
      }
    });

    $("btnToggleFindReplace").onclick = () => toggleFindReplaceDrawer();
    $("btnFindMatchCase").onclick = () => { toggleFindOption("matchCase"); findInputEl.focus(); };
    $("btnFindWholeWord").onclick = () => { toggleFindOption("wholeWord"); findInputEl.focus(); };
    $("btnFindRegex").onclick = () => { toggleFindOption("useRegex"); findInputEl.focus(); };
    $("btnFindInSelection").onclick = () => { toggleFindOption("inSelection"); findInputEl.focus(); };
    $("btnReplacePreserveCase").onclick = () => { toggleFindOption("preserveCase"); repInputEl.focus(); };
    $("btnFindNext").onclick = () => { stepFindMatch(1); findInputEl.focus(); };
    $("btnFindPrev").onclick = () => { stepFindMatch(-1); findInputEl.focus(); };
    $("btnCloseFind").onclick = () => closeFindWidget({ focusEditor: true });
    $("btnReplaceOne").onclick = () => { replaceCurrentFindMatch(); repInputEl.focus(); };
    $("btnReplaceFileAll").onclick = () => { replaceAllFindMatches(); repInputEl.focus(); };

    bindPointerSash($("findWidgetResizeHandle"), {
      getAxis: () => "col",
      onStart: (e) => ({ startX: e.clientX, startW: findState.inputWidthPx }),
      onDrag: (e, st) => {
        const delta = st.startX - e.clientX;
        const nextW = Math.max(150, Math.min(540, Math.round(st.startW + delta)));
        findState.inputWidthPx = nextW;
        $("findWidget")?.style.setProperty("--find-input-width", `${nextW}px`);
      },
      onEnd: () => {
        try { localStorage.setItem("gleam_ide_find_w", String(findState.inputWidthPx)); } catch (_) {}
      },
      onDoubleClick: () => {
        findState.inputWidthPx = 232;
        $("findWidget")?.style.setProperty("--find-input-width", "232px");
        try { localStorage.setItem("gleam_ide_find_w", "232"); } catch (_) {}
      },
    });

    // Statusbar Clicks
    $("stBranch").onclick = () => openGitCenter(state.git?.isRepo ? "branches" : "repo");
    const stGitSync = $("stGitSync");
    if (stGitSync) stGitSync.onclick = () => openGitCenter("remotes");
    $("stDiagnostics").onclick = () => activateBottomTab("problems");
    $("stCursor").onclick = () => promptGoToLine();
    $("stTheme").onclick = () => cycleTheme();

    // Command Palette Modal
    $("paletteInput").oninput = (e) => {
      state.paletteIndex = 0;
      renderPaletteList(e.target.value);
    };
    $("paletteInput").onkeydown = (e) => {
      if (e.key === "Escape") $("paletteOverlay").classList.add("hidden");
      else if (e.key === "ArrowDown") {
        e.preventDefault();
        state.paletteIndex = (state.paletteIndex + 1) % Math.max(1, state.paletteItems.length);
        renderPaletteList(e.target.value);
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        state.paletteIndex = (state.paletteIndex - 1 + Math.max(1, state.paletteItems.length)) % Math.max(1, state.paletteItems.length);
        renderPaletteList(e.target.value);
      } else if (e.key === "Enter") {
        e.preventDefault();
        const picked = state.paletteItems[state.paletteIndex];
        $("paletteOverlay").classList.add("hidden");
        if (picked) picked.action();
      }
    };
    $("paletteOverlay").onclick = (e) => {
      if (e.target === $("paletteOverlay")) $("paletteOverlay").classList.add("hidden");
    };

    // Dialog Modals
    document.querySelectorAll("[data-close-modal]").forEach((btn) => {
      btn.onclick = () => $(btn.dataset.closeModal).classList.add("hidden");
    });

    const btnPickParent = $("btnPickNewProjParent");
    if (btnPickParent) {
      btnPickParent.onclick = async () => {
        const startDir = $("newProjParent")?.value.trim() || state.ideBaseDir || "";
        let chosen = "";
        try {
          const pick = await api("/api/desktop/pick-folder", { body: { startDir } });
          if (pick.supported) {
            if (!pick.cancelled && pick.path) chosen = pick.path;
          } else {
            chosen = await openInIdeDirectoryPicker({
              title: "📂 新規プロジェクト作成先の親フォルダーを選択",
              buttonLabel: "この親フォルダーを選択",
              startDir,
            });
          }
        } catch (_) {}
        if (chosen && $("newProjParent")) {
          $("newProjParent").value = chosen;
        }
      };
    }

    $("btnConfirmNewProject").onclick = async () => {
      const name = $("newProjName").value.trim();
      const template = $("newProjTemplate").value;
      const parent = $("newProjParent")?.value.trim() || state.ideBaseDir || "";
      const data = await api("/api/project/new", { body: { name, template, parent } });
      $("newProjectModal").classList.add("hidden");
      state.tabs = [];
      state.activePath = "";
      state.gitLogCommits = null;
      state.gitSelectedHash = "";
      state.gitCommitDetail = null;
      applyFullState(data);
      if (data.defaultFile) openFile(data.defaultFile);
      toast(`新規プロジェクト '${data.config.name}' を作成しました (${data.workspaceDir})`);
    };

    $("btnSaveSettings").onclick = async () => {
      const next = {
        theme: $("setTheme").value,
        fontSize: parseInt($("setFontSize").value, 10) || 14,
        tabSize: 2,
        formatOnSave: $("setFormatOnSave").checked,
        autoSave: $("setAutoSave").checked,
        minimap: $("setMinimap").checked,
        wordWrap: Boolean($("setWordWrap")?.checked),
        includeBuild: $("setIncludeBuild").checked,
        customPaths: {
          gleamPath: $("setGleamPath").value.trim(),
          erlangPath: $("setErlPath").value.trim(),
          nodePath: $("setNodePath").value.trim(),
        },
      };
      const res = await api("/api/settings", { body: next });
      state.settings = res.settings;
      state.toolchain = res.toolchain;
      $("settingsModal").classList.add("hidden");
      applySettingsToDOM();
      renderStatusBar();
      renderEditorLayer();
      refreshFileTree();
      toast("設定を保存しました");
    };

    // Global IDE Keyboard Shortcuts (VS Code Standard Keybindings + Menubar Keyboard Navigation)
    let chordPendingK = false;
    let chordTimer = null;

    window.addEventListener("keydown", (e) => {
      if (e.defaultPrevented || e.isComposing || e.keyCode === 229) return;

      // Close Find Widget on Escape when focused inside code editor (after autocomplete is closed)
      if (
        e.key === "Escape" &&
        findState.open &&
        state.acItems.length === 0 &&
        !state.activeTopMenuId &&
        (document.activeElement === textarea || document.activeElement === secTextarea)
      ) {
        e.preventDefault();
        closeFindWidget({ focusEditor: true });
        return;
      }

      // VS Code Find Option Shortcuts (Alt+C / Alt+W / Alt+R / Alt+L / Alt+P) anywhere while Find Widget is open
      if (findState.open && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
        const k = (e.key || "").toLowerCase();
        if (k === "c") { e.preventDefault(); toggleFindOption("matchCase"); return; }
        if (k === "w") { e.preventDefault(); toggleFindOption("wholeWord"); return; }
        if (k === "r") { e.preventDefault(); toggleFindOption("useRegex"); return; }
        if (k === "l") { e.preventDefault(); toggleFindOption("inSelection"); return; }
        if (k === "p" && findState.replaceOpen) { e.preventDefault(); toggleFindOption("preserveCase"); return; }
      }

      // 1. Keyboard Navigation when Top Menubar is Open!
      if (state.activeTopMenuId) {
        const menuOrder = buildTopMenuDefinitions().map((d) => d.id);
        const curMenuIdx = menuOrder.indexOf(state.activeTopMenuId);
        const openMenuEl = document.querySelector(`#menubar > .menu-item[data-menu="${state.activeTopMenuId}"]`);
        const dropdown = openMenuEl?.querySelector(".menu-dropdown");

        if (e.key === "Escape") {
          e.preventDefault();
          closeAllTopMenus();
          if (hasActiveCodeEditor()) textarea.focus();
          return;
        }
        if (e.key === "ArrowRight") {
          e.preventDefault();
          const focused = dropdown?.querySelector(".menu-entry.focused");
          if (focused && focused.dataset.hasSubmenu === "1" && !focused.classList.contains("submenu-open")) {
            focused.click();
          } else {
            const nextId = menuOrder[(curMenuIdx + 1) % menuOrder.length];
            openTopMenuById(nextId, true);
          }
          return;
        }
        if (e.key === "ArrowLeft") {
          e.preventDefault();
          const openSubEntry = dropdown?.querySelector(".menu-entry.submenu-open");
          if (openSubEntry) {
            openSubEntry.classList.remove("submenu-open");
            openSubEntry.classList.add("focused");
          } else {
            const prevId = menuOrder[(curMenuIdx - 1 + menuOrder.length) % menuOrder.length];
            openTopMenuById(prevId, true);
          }
          return;
        }
        if (e.key === "ArrowDown" || e.key === "ArrowUp") {
          e.preventDefault();
          const activeSubPanel = dropdown?.querySelector(".menu-entry.submenu-open > .menu-submenu-panel");
          const scope = activeSubPanel || dropdown;
          if (!scope) return;
          const entries = Array.from(scope.children).filter(
            (el) => el.classList.contains("menu-entry") && !el.classList.contains("disabled")
          );
          if (entries.length === 0) return;
          let idx = entries.findIndex((el) => el.classList.contains("focused"));
          entries.forEach((el) => el.classList.remove("focused"));
          if (idx < 0) idx = e.key === "ArrowDown" ? 0 : entries.length - 1;
          else idx = (idx + (e.key === "ArrowDown" ? 1 : -1) + entries.length) % entries.length;
          entries[idx].classList.add("focused");
          return;
        }
        if (e.key === "Enter" || e.key === " ") {
          const activeSubPanel = dropdown?.querySelector(".menu-entry.submenu-open > .menu-submenu-panel");
          const scope = activeSubPanel || dropdown;
          const focused = scope?.querySelector(".menu-entry.focused");
          if (focused) {
            e.preventDefault();
            focused.click();
            return;
          }
        }
      }

      const ctrl = e.ctrlKey || e.metaKey;

      // Handle VS Code Ctrl+K two-key chords (Ctrl+K Ctrl+O, Ctrl+K Ctrl+S, Ctrl+K Z, Ctrl+K F12, Ctrl+K Ctrl+W)
      if (chordPendingK) {
        chordPendingK = false;
        clearTimeout(chordTimer);
        if ((e.key === "o" || e.key === "O") && ctrl) {
          e.preventDefault();
          promptOpenWorkspace({ useInIdeBrowser: true });
          return;
        }
        if ((e.key === "s" || e.key === "S") && ctrl) {
          e.preventDefault();
          openKeyboardShortcutsModal();
          return;
        }
        if ((e.key === "w" || e.key === "W") && ctrl) {
          e.preventDefault();
          closeAllTabs();
          return;
        }
        if (e.key === "u" || e.key === "U") {
          e.preventDefault();
          closeSavedTabs();
          return;
        }
        if ((e.key === "c" || e.key === "C") && ctrl && e.shiftKey) {
          e.preventDefault();
          copyActiveFilePath(true);
          return;
        }
        if (e.key === "z" || e.key === "Z") {
          e.preventDefault();
          toggleZenMode();
          return;
        }
        if ((e.key === "m" || e.key === "M") && ctrl) {
          e.preventDefault();
          toggleMaximizeEditorArea();
          return;
        }
        if (e.key === "F12") {
          e.preventDefault();
          openDefinitionToSide();
          return;
        }
      }
      if (ctrl && !e.shiftKey && !e.altKey && (e.key === "k" || e.key === "K")) {
        e.preventDefault();
        chordPendingK = true;
        clearTimeout(chordTimer);
        chordTimer = setTimeout(() => { chordPendingK = false; }, 1600);
        return;
      }

      if (ctrl && e.shiftKey && (e.key === "P" || e.key === "p")) {
        e.preventDefault();
        openPalette("commands");
      } else if (e.key === "F1") {
        e.preventDefault();
        openPalette("commands");
      } else if (ctrl && !e.shiftKey && (e.key === "p" || e.key === "P")) {
        e.preventDefault();
        openPalette("files");
      } else if (ctrl && e.shiftKey && (e.key === "O" || e.key === "o")) {
        e.preventDefault();
        openPalette("symbols");
      } else if (ctrl && !e.shiftKey && !e.altKey && (e.key === "n" || e.key === "N")) {
        e.preventDefault();
        promptNewFile("src/");
      } else if (ctrl && e.altKey && (e.key === "n" || e.key === "N")) {
        e.preventDefault();
        openNewProjectModal();
      } else if (ctrl && !e.shiftKey && !e.altKey && (e.key === "w" || e.key === "W")) {
        e.preventDefault();
        closeActiveTab();
      } else if (ctrl && e.key === "Tab") {
        e.preventDefault();
        cycleOpenTabs(e.shiftKey ? -1 : 1);
      } else if (ctrl && !e.shiftKey && !e.altKey && (e.key === "b" || e.key === "B")) {
        e.preventDefault();
        toggleLeftSidebar();
      } else if (ctrl && e.altKey && (e.key === "b" || e.key === "B")) {
        e.preventDefault();
        toggleRightInspector();
      } else if (ctrl && e.key === "`") {
        e.preventDefault();
        activateBottomTab("terminal");
        $("termInput")?.focus();
      } else if (ctrl && e.shiftKey && (e.key === "E" || e.key === "e")) {
        e.preventDefault();
        activateSidebar("explorer");
      } else if (ctrl && e.shiftKey && (e.key === "D" || e.key === "d")) {
        e.preventDefault();
        activateSidebar("debug");
      } else if (ctrl && e.shiftKey && (e.key === "M" || e.key === "m")) {
        e.preventDefault();
        activateBottomTab("problems");
      } else if (ctrl && e.shiftKey && (e.key === "U" || e.key === "u")) {
        e.preventDefault();
        activateBottomTab("output");
      } else if (ctrl && e.shiftKey && (e.key === "Y" || e.key === "y")) {
        e.preventDefault();
        activateBottomTab("debug-console");
      } else if (!ctrl && e.altKey && !e.shiftKey && (e.key === "z" || e.key === "Z")) {
        e.preventDefault();
        toggleWordWrapSetting();
      } else if (!ctrl && e.altKey && e.shiftKey && (e.code === "Digit0" || e.key === "0")) {
        e.preventDefault();
        toggleSplitOrientation();
      } else if (ctrl && (e.key === "=" || e.key === "+")) {
        e.preventDefault();
        adjustEditorZoom(1);
      } else if (ctrl && e.key === "-") {
        e.preventDefault();
        adjustEditorZoom(-1);
      } else if (ctrl && e.key === "0") {
        e.preventDefault();
        adjustEditorZoom(0);
      } else if (!ctrl && e.altKey && !e.shiftKey && e.key === "ArrowLeft") {
        e.preventDefault();
        navigateHistoryStep(-1);
      } else if (!ctrl && e.altKey && !e.shiftKey && e.key === "ArrowRight") {
        e.preventDefault();
        navigateHistoryStep(1);
      } else if (!ctrl && e.altKey && !e.shiftKey && e.key === "ArrowUp" && document.activeElement === textarea) {
        e.preventDefault();
        editorMoveLine(-1);
      } else if (!ctrl && e.altKey && !e.shiftKey && e.key === "ArrowDown" && document.activeElement === textarea) {
        e.preventDefault();
        editorMoveLine(1);
      } else if (!ctrl && e.altKey && e.shiftKey && e.key === "ArrowUp" && document.activeElement === textarea) {
        e.preventDefault();
        editorCopyLine(-1);
      } else if (!ctrl && e.altKey && e.shiftKey && e.key === "ArrowDown" && document.activeElement === textarea) {
        e.preventDefault();
        editorCopyLine(1);
      } else if (ctrl && e.shiftKey && (e.key === "K" || e.key === "k") && document.activeElement === textarea) {
        e.preventDefault();
        editorDeleteLine();
      } else if (ctrl && !e.shiftKey && (e.key === "l" || e.key === "L") && document.activeElement === textarea) {
        e.preventDefault();
        editorSelectLine();
      } else if (ctrl && !e.shiftKey && (e.key === "d" || e.key === "D") && document.activeElement === textarea) {
        e.preventDefault();
        editorSelectWord();
      } else if (ctrl && e.key === "]" && document.activeElement === textarea) {
        e.preventDefault();
        editorIndentLines(false);
      } else if (ctrl && e.key === "[" && document.activeElement === textarea) {
        e.preventDefault();
        editorIndentLines(true);
      } else if (!ctrl && e.shiftKey && e.altKey && (e.key === "A" || e.key === "a") && document.activeElement === textarea) {
        e.preventDefault();
        toggleBlockComment();
      } else if (ctrl && !e.shiftKey && !e.altKey && (e.key === "h" || e.key === "H")) {
        e.preventDefault();
        toggleFindWidget(true, true);
      } else if (ctrl && e.shiftKey && !e.altKey && (e.key === "H" || e.key === "h")) {
        e.preventDefault();
        if (getActiveTab()?.kind === "git") openGitCenter("history");
        else { activateSidebar("search"); $("wsReplaceInput").focus(); }
      } else if (e.key === "F3") {
        e.preventDefault();
        stepFindMatch(e.shiftKey ? -1 : 1);
      } else if (e.key === "F8") {
        e.preventDefault();
        jumpToDiagnostic(e.shiftKey ? -1 : 1);
      } else if (e.key === "F9") {
        e.preventDefault();
        startDebugging();
      } else if (e.key === "F5" && e.shiftKey && state.debugSession) {
        e.preventDefault();
        debugStep("stop");
      } else if (ctrl && e.shiftKey && e.altKey && (e.key === "S" || e.key === "s")) {
        e.preventDefault();
        saveActiveFileAs();
      } else if (e.shiftKey && e.altKey && (e.key === "C" || e.key === "c")) {
        e.preventDefault();
        copyActiveFilePath(false);
      } else if (ctrl && !e.shiftKey && (e.key === "s" || e.key === "S")) {
        e.preventDefault();
        saveActiveFile();
      } else if (ctrl && e.shiftKey && (e.key === "S" || e.key === "s")) {
        e.preventDefault();
        saveAllFiles();
      } else if (ctrl && !e.shiftKey && (e.key === "f" || e.key === "F")) {
        e.preventDefault();
        toggleFindWidget(true, false);
      } else if (ctrl && e.shiftKey && (e.key === "F" || e.key === "f")) {
        e.preventDefault();
        activateSidebar("search");
        $("wsSearchInput").focus();
      } else if (ctrl && e.shiftKey && (e.key === "X" || e.key === "x")) {
        e.preventDefault();
        activateSidebar("packages");
        $("pkgSearchInput").focus();
      } else if (ctrl && e.shiftKey && (e.key === "G" || e.key === "g")) {
        e.preventDefault();
        activateSidebar("git");
      } else if (ctrl && !e.shiftKey && (e.key === "g" || e.key === "G")) {
        e.preventDefault();
        promptGoToLine();
      } else if (ctrl && (e.key === "j" || e.key === "J")) {
        e.preventDefault();
        toggleBottomPanel();
      } else if (ctrl && e.shiftKey && !e.altKey && (e.key === "T" || e.key === "t")) {
        e.preventDefault();
        reopenLastClosedTab();
      } else if (ctrl && e.key === "\\") {
        e.preventDefault();
        toggleSplitEditorView();
      } else if (ctrl && e.key === ",") {
        e.preventDefault();
        openSettingsModal();
      } else if (e.shiftKey && e.altKey && (e.key === "F" || e.key === "f")) {
        e.preventDefault();
        formatActiveDocument();
      } else if (ctrl && e.shiftKey && (e.key === "B" || e.key === "b")) {
        e.preventDefault();
        buildProject();
      } else if (e.key === "F5") {
        e.preventDefault();
        if (state.debugSession) debugStep("continue");
        else runProject();
      } else if (e.key === "F10" && state.debugSession) {
        e.preventDefault();
        debugStep("step_over");
      } else if (e.key === "F11" && !e.shiftKey && state.debugSession) {
        e.preventDefault();
        debugStep("step_into");
      } else if (ctrl && !e.shiftKey && (e.key === "o" || e.key === "O")) {
        e.preventDefault();
        promptOpenWorkspace();
      } else if (e.shiftKey && e.altKey && (e.key === "R" || e.key === "r")) {
        e.preventDefault();
        revealInExplorer(getActiveOrLastFilePath());
      } else if (e.key === "F11" && !ctrl && !e.shiftKey && !state.debugSession) {
        e.preventDefault();
        api("/api/desktop/window", { body: { action: "fullscreen" } }).catch(() => {});
      } else if (e.key === "F11" && e.shiftKey && state.debugSession) {
        e.preventDefault();
        debugStep("step_out");
      } else if (e.key === "F12" && !e.shiftKey) {
        e.preventDefault();
        goToDefinition();
      } else if (e.key === "F12" && e.shiftKey) {
        e.preventDefault();
        findAllReferences();
      } else if (e.key === "F2") {
        e.preventDefault();
        renameSymbol();
      } else if (e.altKey && (e.key === "t" || e.key === "T")) {
        e.preventDefault();
        switchTargetMode(state.config.target === "javascript" ? "erlang" : "javascript");
      } else if (
        !ctrl && !e.altKey && !e.shiftKey &&
        (e.key === "ArrowUp" || e.key === "ArrowDown") &&
        getActiveTab()?.kind === "git" &&
        state.gitSubtab === "history" &&
        $("paletteOverlay").classList.contains("hidden") &&
        $("quickInputModal").classList.contains("hidden") &&
        $("quickConfirmModal").classList.contains("hidden") &&
        $("folderBrowserModal").classList.contains("hidden") &&
        !["INPUT", "TEXTAREA", "SELECT"].includes(document.activeElement?.tagName || "")
      ) {
        e.preventDefault();
        stepGitCommitSelection(e.key === "ArrowUp" ? -1 : 1);
      }
    });
  }

  initPanelResizers();
  bindEvents();
  bootstrap();
})();
