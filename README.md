# Gleam Studio IDE

**Gleam Studio IDE** は、Go (Golang) で構築された高速・省メモリ・単一実行ファイル型の **Gleam 言語向けローカルデスクトップ統合開発環境 (IDE)** です。

**BEAM (Erlang/OTP) モード** と **JavaScript (ES Modules) モード** をワンクリック（または `Alt+T`）で即座に切り替えられるほか、Gleam ソースコードだけでなく **PDF・CSV/TSV（列ごとの色分け編集）・JSON（RFC 8259 厳密構文チェック）・EXE/バイナリ（フリーズ防止 Hex エディタ & PE ヘッダ検査）** の参照・編集にも対応しています。

- **ライセンス**: [MIT License](./LICENSE.txt)（サードパーティ表記・商標免責: [THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md)）
- **外部ライブラリ依存ゼロ**: Go 標準ライブラリのみで実装（`CGO_ENABLED=0`）・フロントエンドも完全内蔵（外部 CDN 通信なし・オフライン動作）

---

## 目次

1. [起動の前提条件・動作環境](#起動の前提条件動作環境)
2. [クイックスタート（起動方法）](#クイックスタート起動方法)
3. [主な機能一覧](#主な機能一覧)
4. [主要なキーボードショートカット](#主要なキーボードショートカット)
5. [コマンドライン起動オプション](#コマンドライン起動オプション)
6. [ソースコードからのビルド・テスト方法](#ソースコードからのビルドテスト方法)
7. [ディレクトリ構成](#ディレクトリ構成)
8. [トラブルシューティング / FAQ](#トラブルシューティング--faq)
9. [ライセンス・著作権表記](#ライセンス著作権表記)

---

## 起動の前提条件・動作環境

他の人がダウンロードしてすぐに使い始められるよう、「**① そのまま起動するための必須環境**」「**② 導入すると連携が強化される任意ツール**」「**③ ソースからビルドする場合の環境**」の 3 段階に分かれています。

### 1. `gleam-ide.exe` をそのまま起動する場合（必須要件）

| 項目 | 要件・詳細 |
| :--- | :--- |
| **対応 OS** | **Windows 10**（Version 1809 以降）または **Windows 11**（64-bit / `x86_64`） |
| **WebView2 ランタイム** | **Microsoft Edge WebView2 Runtime**（または Microsoft Edge 本体）<br>※ Windows 11 および現行の Windows 10 には **OS 標準でプリインストール済み** のため、通常は追加作業なしでそのままデスクトップウィンドウが起動します。<br>※ Windows Sandbox や LTSC 等で WebView2 が未導入の場合は、起動時に案内ダイアログが表示され、既定ブラウザでのフォールバック起動、または [Microsoft 公式 Edge WebView2 Evergreen Runtime](https://developer.microsoft.com/ja-jp/microsoft-edge/webview2/) の導入で利用できます。 |
| **Gleam / Erlang / Node** | **必須ではありません（未インストールでも即動作）**<br>内蔵の **Go 製ネイティブ Gleam エンジン**（コンパイラ・型解析器・AST フォーマッタ・JS/Erlang コード生成器・BEAM アクター VM）が同梱されているため、クリーンな PC でもダウンロード直後から編集・整形・ビルド・実行・ステップデバッグ・テスト・REPL が動作します。 |
| **ネットワーク接続** | **不要（完全オフライン動作）**<br>内部通信はローカルループバック（`127.0.0.1` の空きポート）のみで完結し、外部へポートを公開しません。 |

### 2. さらに本格的に開発するための連携ツール（任意・推奨）

以下のツールがシステムの `PATH` にインストールされている場合（または IDE 内の **`⚙ 設定 (Ctrl+,)`** でパスを指定した場合）、IDE が自動検出して実機ツールチェーンと連携します。

| 外部ツール | 必須 / 任意 | 推奨バージョン | インストール時に有効化される機能（未導入時の動作） |
| :--- | :---: | :--- | :--- |
| **Node.js** (`node`)<br>*(または `deno` / `bun`)* | 任意（推奨） | Node.js 18 LTS 以降 | **JavaScript モード**で生成した ES Modules (`.mjs`) および JS FFI を実機 V8 ランタイム上でネイティブ実行・ユニットテスト実行します。（未導入時は内蔵エバリュエータで評価） |
| **Gleam CLI** (`gleam`) | 任意 | Gleam 1.0 以降 | 公式 `gleam build` / `gleam run` / `gleam format` と自動連携し、Hex.pm パッケージの実機取得・ビルドを行います。（未導入時は内蔵 Go コンパイラ & AST フォーマッタが処理） |
| **Erlang/OTP** (`erl`) | 任意 | OTP 26 以降 | 公式 `gleam` CLI と組み合わせて **BEAM モード**の実機 Erlang VM 実行を行います。（未導入時は内蔵 Go BEAM アクター VM が軽量プロセス・PID・Subject 通信を実行・可視化） |
| **Git** (`git`) | 任意（推奨） | Git 2.30 以降 | GUI による完全な Git 操作（変更履歴タイムライン、コミットごとの左右比較 Before/After・統合コード差分、Stage / Unstage / 破棄、Commit / Amend / Revert、Push / Pull / Fetch、ブランチ作成・切替・マージ・削除、リモート `origin` 管理、Stash・タグ・`git init`・`git clone`）を有効化します。 |

> **確認方法**: IDE 起動後、画面左下のステータスバー（例: `Go Native Gleam Engine · Node v24.x.x`）で現在自動検出されているランタイムを一目で確認できます。

### 3. ソースコードからビルドする場合の前提条件

- **Go**: **Go 1.24 以降**（[go.dev/dl](https://go.dev/dl/)）
- **C コンパイラ不要**: `go.mod` の外部パッケージ依存は **0 件** かつ `CGO_ENABLED=0` でビルドできるため、GCC / MinGW / Visual Studio Build Tools 等は一切不要です。
- **macOS / Linux での利用**: ソースから `go build ./cmd/gleam-ide` でビルドすると、ローカルサーバーを起動して既定ブラウザ（`open` / `xdg-open`）または `--no-window` モードで全 IDE 機能を利用できます。

---

## クイックスタート（起動方法）

### Windows デスクトップアプリとして起動

1. リポジトリ直下の **`gleam-ide.exe`** をダブルクリックします（または PowerShell から `.\gleam-ide.exe` を実行）。
2. 黒いコマンドプロンプト画面や外部ブラウザを開かず、**独立した Windows ネイティブデスクトップアプリ**（Windows 11 ダークタイトルバー・高 DPI 対応・専用タスクバーアイコン付き）として起動します。
3. 初回起動時は同梱のデュアルターゲット・サンプルプロジェクト（`./demo_project`）が自動で開きます。
   - 上部ツールバーの **`▶ 実行` (`F5`)** を押すとすぐにプログラムが実行されます。
   - 上部中央の **`⚡ BEAM Mode` / `🟨 JavaScript Mode`** をクリックするとターゲットが即座に切り替わります。
   - 自分のプロジェクトを開く場合は、上部メニュー **`ファイル` → `フォルダーを開く...` (`Ctrl+O`)** からネイティブフォルダ選択ダイアログで選択してください。
4. ウィンドウ右上の `×`（または `Alt+F4`）で閉じると、内部エンジンも自動的にクリーン終了します。

> **💡 初回起動時に「Windows によって PC が保護されました」(SmartScreen) と表示された場合**  
> 個人・OSS 配布の未署名 `.exe` を Web からダウンロードした場合、Windows Defender SmartScreen の確認画面が表示されることがあります。  
> 画面内の **「詳細情報」** をクリックし、**「実行」** を押すと起動できます（不安な場合は下記の [ソースコードからのビルド方法](#ソースコードからのビルドテスト方法) で数秒で自己ビルドすることも可能です）。

---

## 主な機能一覧

### 1. JavaScript モード ⇄ BEAM モード シームレス切替
- `gleam.toml` の `target = "erlang"` ⇄ `target = "javascript"` および `[javascript]` 設定（`nodejs` / `deno` / `bun`、TypeScript `.d.ts` 型定義出力）を自動同期。
- `@external(erlang, ...)` / `@external(javascript, ...)`、`@target(...)`、ターゲット専用標準ライブラリ（`gleam/erlang/process` 等）の静的互換性診断とワンクリック・クイックフィックス。
- 右インスペクタで編集中の `.gleam` コードから生成される **JavaScript (`.mjs`)**・**TypeScript 宣言 (`.d.ts`)**・**Erlang (`.erl`)** をリアルタイム比較プレビュー。
- BEAM モード実行時は生成された軽量プロセス（PID・Reductions・`Subject` メールボックス送受信数）を **BEAM プロセスインスペクタ** で可視化。

### 2. マルチフォーマット対応（PDF / CSV / JSON / EXE・バイナリの参照と編集）
Gleam コード以外の実務ファイルも同じワークスペース内でフリーズなく快適に扱えます（`demo_project/` 内にすぐ試せるサンプルファイルを同梱しています）。

- **📕 PDF ビューア & バイナリ切替 (`.pdf`)**:
  - IDE 内で PDF ドキュメントをそのままページスクロール・拡大縮小・テキスト選択して参照可能。上部ツールバーから `🔢 Hex バイナリ編集` へ切り替えることもできます。
- **📊 Rainbow CSV / TSV カラフル列エディタ (`.csv`, `.tsv`)**:
  - 見やすい 8 色パレットで **各列を自動的に色分け表示** します。
  - **カラフル列テーブル編集モード**: スプレッドシート形式でセルや列ヘッダーを直接編集、行の絞り込みフィルタ、行・列の追加／削除に対応。
  - **Rainbow CSV テキスト編集モード**: カンマ／タブ区切りやダブルクォートを認識し、生テキスト上でも列ごとに同じ色でハイライト編集可能。
- **{} JSON 厳密構文バリデータ & ツリー表示 (`.json`, `.webmanifest`)**:
  - 開いた瞬間および入力のたびに **RFC 8259 準拠の構文チェック** をリアルタイム実行し、上部に **`✓ 有効な JSON`**（緑）または **`✕ JSON 記法エラー`**（赤）を明示。
  - 末尾カンマ、シングルクォート、コメント混入（`//`）、クォート漏れキー、閉じ括弧不足などを具体的な日本語メッセージと正確な行・列で指摘し、赤波線・下部の「⚠ 問題」パネル・エラー箇所ジャンプと連動。
  - ワンクリック **`✨ 整形 (Pretty Print)`**、**`🗜 1行圧縮 (Minify)`**、分割ペインでの **`🌳 JSON ツリー表示`** に対応。
- **⚙ フリーズしない EXE / バイナリ Hex エディタ & PE インスペクタ (`.exe`, `.dll`, `.syso`, `.bin`, `.wasm`, `.beam` 等)**:
  - 数十 MB の `gleam.exe` 等を誤ってクリックしても文字列バッファへ読み込まず、**4KB 単位の高速ページング (`O(1)`)** で即座に表示。
  - Windows PE ヘッダ（アーキテクチャ、GUI/CUI サブシステム、エントリーポイント、セクション一覧）と SHA-256 を自動解析。
  - 16進数（`00`〜`FF`）および ASCII セルを直接編集して `Ctrl+S` でインプレース保存可能。
- **🛡 大容量テキスト保護モード**: 1MB を超える巨大テキストファイルも先頭 1MB プレビュー＋Hex エディタ連携により UI フリーズと意図しない切り詰め上書きを防止します。

### 3. 総合 IDE 機能・落ち着いた VS Code 風 UI
- **ドラッグ可変パネル**: 左サイドバー・右ターゲットインスペクタ・下部パネル・分割エディタの境界を自由にドラッグ調整（幅・高さを自動記憶、ダブルクリックで標準サイズにリセット）。
- **言語インテリジェンス**: オートコンプリート (`Ctrl+Space`)、型シグネチャ＆ドキュメントホバー、定義へ移動 (`F12` / `Ctrl+Click`)、参照検索 (`Shift+F12`)、クロスファイル・シンボルリネーム (`F2`)、AST コード整形 (`Shift+Alt+F`)。
- **ステップデバッガ & 両ターゲット比較テスト**: ブレークポイント、Step Over/Into/Out、ローカル変数・Watch 式評価、JavaScript vs BEAM 両ターゲット一括テスト比較。
- **VS Code 風 Hex パッケージ拡張機能マーケットプレイス**: パッケージ概要、ターゲット対応状況、提供モジュールと API シグネチャ、実践サンプルコードのワンクリック展開、依存関係・更新履歴を詳細確認して `gleam.toml` を管理。
- **完全 GUI 対応 Git 管理センター & 変更履歴コード差分インスペクタ (`Ctrl+Shift+H` / `Ctrl+Shift+G`)**:
  - **変更履歴 & コード変更差分**: コミットタイムラインから任意の履歴を選択すると、変更ファイル一覧・追加/削除行数に加え、**左右比較（変更前 Before / 変更後 After）** と **統合差分（Unified Diff）** を切り替えて「どのコミットでどんなコード変更をしたか」や当時のファイル全文スナップショットを確認可能。
  - **一通りの Git 操作を GUI 完結**: `git init` / `git clone`、Stage / Unstage / 変更破棄、Commit / `--amend` / `Commit & Push` / `Revert`、**Push / Pull / Fetch**（上流 `-u` 自動設定・`--rebase` 対応）、**ブランチ管理**（作成・切替・マージ・名前変更・削除・リモート追跡）、**リモート管理**（`origin` 等の追加・URL 変更・削除）、**レポジトリ設定・Stash・タグ管理**に対応。
- **対話型 Gleam REPL・統合ターミナル・5 種のカラーテーマ**（標準: `VS Code Dark Modern`）。

---

## 主要なキーボードショートカット

| ショートカット | 機能 |
| :--- | :--- |
| `F5` | 現在のターゲットモードでプロジェクトを実行（デバッグ中は続行） |
| `Alt+T` | **JavaScript モード ⇄ BEAM モード** を即時切替 |
| `F9` | ステップデバッグを開始 |
| `F10` / `F11` / `Shift+F11` | デバッグ: ステップオーバー / ステップイン / ステップアウト |
| `Ctrl+Shift+B` | 現在のターゲットでプロジェクトをビルド |
| `Shift+Alt+F` | ドキュメント整形（Gleam AST 整形 / JSON Pretty Print / CSV 整形） |
| `Ctrl+S` / `Ctrl+Shift+S` | 保存（テキスト・CSV・JSON・バイナリ Hex 変更） / すべて保存 |
| `Ctrl+O` | フォルダーを開く（ネイティブフォルダ選択ダイアログ） |
| `Shift+Alt+R` | 現在のファイルを Windows エクスプローラーで表示 |
| `Ctrl+P` | ファイル名検索でクイックオープン |
| `Ctrl+Shift+P` / `F1` | コマンドパレットを開く |
| `Ctrl+Shift+O` | ワークスペース内のシンボル（関数・型）へ移動 |
| `F12` / `Shift+F12` / `F2` | 定義へ移動 / すべての参照を検索 / シンボルの名前変更 |
| `Ctrl+F` / `Ctrl+Shift+F` | ファイル内検索・置換 / ワークスペース全文検索・一括置換 |
| `Ctrl+\` / `Ctrl+J` | 分割エディタ表示切替 / 下部パネル表示切替 |
| `Ctrl+Shift+X` | Hex パッケージ拡張機能パネルを表示 |
| `Ctrl+Shift+G` | Git ソース管理サイドバーを表示 |
| `Ctrl+Shift+H` | **Git 管理センター（変更履歴 & 左右比較コード差分・ブランチ・リモート）** を開く |
| `Ctrl+,` | IDE 設定モーダルを開く |

---

## コマンドライン起動オプション

デスクトップからのダブルクリック起動のほか、ターミナルから以下のフラグを指定して起動できます。

```powershell
# デフォルト起動（カレントに gleam.toml があればそのフォルダ、なければ ./demo_project を開く）
.\gleam-ide.exe

# 指定したプロジェクトフォルダを直接開いて起動
.\gleam-ide.exe --workspace C:\path\to\your_gleam_project

# デスクトップウィンドウを開かず、ヘッドレス / Web サーバーモードで起動（既定ポート: 8420）
.\gleam-ide.exe --no-window --port 8420 --workspace C:\path\to\your_gleam_project
```

| オプション | 既定値 | 説明 |
| :--- | :--- | :--- |
| `--workspace` | 自動判定 (`./demo_project`) | 起動時に開くワークスペース（Gleam プロジェクト）のディレクトリパス |
| `--no-window` | `false` | ネイティブ GUI ウィンドウを開かずローカル HTTP サーバーとして起動（CI・ブラウザ利用向け） |
| `--host` | `127.0.0.1` | バインドするループバックインターフェース |
| `--port` | `0`（自動割当） | ローカル待受ポート（`--no-window` 指定かつ `0` の場合は `8420` を優先使用） |

---

## ソースコードからのビルド・テスト方法

Go 1.24 以降がインストールされていれば、外部パッケージのダウンロードなしで即座にテスト・ビルドできます。

```powershell
# 1. 全ユニットテスト & E2E テストの実行（Gleam / JS / BEAM / PDF / CSV / JSON / EXE Hex 検証）
$env:CGO_ENABLED = "0"
go test ./... -v

# 2. Windows ネイティブ GUI デスクトップアプリ (gleam-ide.exe) のビルド
#    (-H=windowsgui により起動時の黒いコンソールウィンドウを抑止します)
$env:CGO_ENABLED = "0"
go build -ldflags "-H=windowsgui" -o gleam-ide.exe ./cmd/gleam-ide
```

> **注意**: すでに `gleam-ide.exe` を起動中の場合、Windows の仕様により実行中ファイルへの直接上書き保存がロックされます。再ビルドする際は起動中の **Gleam Studio IDE ウィンドウを閉じてから** `go build` を実行してください。

<details>
<summary>アイコンリソース（<code>.ico</code> / <code>.syso</code> / <code>.png</code>）を再生成する場合</summary>

```powershell
go run ./tools/gen_icon
```
`cmd/gleam-ide/gleam_ide.ico`、`cmd/gleam-ide/rsrc_windows_amd64.syso`（Windows PE アイコンリソース）、および `internal/server/web/icon-*.png` がピュア Go で一括生成されます。
</details>

---

## ディレクトリ構成

```text
.
├── cmd/gleam-ide/             # アプリケーションエントリーポイント & Win32 / WebView2 ネイティブホスト
│   ├── main.go                # CLI フラグ解析・ローカル IPC サーバー起動・終了制御
│   ├── desktop_windows.go     # Win32 ウィンドウ・ダークタイトルバー・WebView2 COM・ネイティブダイアログ
│   ├── desktop_other.go       # macOS / Linux 向けブラウザ起動フォールバック
│   ├── gleam_ide.ico          # アプリケーションアイコン
│   └── rsrc_windows_amd64.syso# Windows 実行ファイル埋め込みリソース（タスクバー・エクスプローラーアイコン）
├── internal/
│   ├── gleam/                 # Go 製ネイティブ Gleam コンパイラ・型解析・フォーマッタ・JS/Erlang 生成・BEAM VM
│   ├── toolchain/             # gleam.toml パーサ、外部 CLI 自動検出 (gleam/node/erl/git)、Hex パッケージカタログ
│   ├── workspace/             # ファイルツリー、Git 連携、PDF/CSV/JSON/PE バイナリ判定、4KB Hex スライス読み書き
│   ├── procutil/              # Windows サブプロセス実行時のコンソール非表示制御 (CREATE_NO_WINDOW)
│   └── server/                # REST API ハンドラ & embed.FS による内蔵フロントエンド (web/)
├── tools/gen_icon/            # マルチ解像度アイコン & Win32 COFF (.syso) 自動生成ツール
├── demo_project/              # 初回起動時にすぐ試せるデュアルターゲット Gleam + PDF/CSV/JSON サンプル
├── LICENSE.txt                # MIT ライセンス全文
└── THIRD_PARTY_NOTICES.md     # Go 標準ライブラリライセンス表記および商標に関する案内
```

---

## トラブルシューティング / FAQ

- **Q. `gleam` や `node` をあとからインストールしたのに認識されません**  
  A. `PATH` 環境変数の更新を反映するため、`gleam-ide.exe` を一度再起動するか、上部右端の **`⚙`（設定 / `Ctrl+,`）** から `gleam.exe`・`erl.exe`・`node.exe` のフルパスを直接指定して保存してください。
- **Q. `gleam.exe` などの大きな実行ファイルを開いても大丈夫ですか？**  
  A. はい。バイナリ安全表示モードにより 4KB ずつのページング読み込みを行うため、フリーズすることなく PE ヘッダ情報の確認や Hex バイト編集が可能です（なお、OS 上で現在実行中の `.exe` 自体は Windows により書き込みロックされるため、保存は停止中のファイルに対して行ってください）。
- **Q. WebView2 のキャッシュデータはどこに保存されますか？**  
  A. `%LOCALAPPDATA%\GleamStudioIDE\WebView2Data` に分離保存されます。アンインストール時は `gleam-ide.exe` とこのフォルダを削除するだけで環境に一切ゴミが残りません。

---

## ライセンス・著作権表記

本ソフトウェアは **[MIT License](./LICENSE.txt)** の下で公開されています（`Copyright (c) 2026 ra-mendaisuki`）。  
商用・非商用を問わず、ライセンス条文に従い自由にご利用・改変・再配布いただけます。

配布バイナリに含まれる Go 標準ライブラリの著作権表示および関連エコシステムの商標表記については **[THIRD_PARTY_NOTICES.md](./THIRD_PARTY_NOTICES.md)** をご参照ください。
