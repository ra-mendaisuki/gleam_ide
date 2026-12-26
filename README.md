# Gleam Studio IDE

**Gleam Studio IDE** は、ネイティブコンパイル言語 **Go (Golang)** で構築された高速・省メモリ・単一実行ファイル型の **Gleam 専用統合開発環境 (IDE)** です。  
**BEAM (Erlang/OTP) モード** と **JavaScript (ES Modules) モード** をワンクリック（または `Alt+T`）で即座に切り替えられ、一般的な商用IDEが備える機能を網羅しています。

---

## 特長・搭載機能一覧

### 1. ハイパフォーマンス Go ネイティブアーキテクチャ
- `embed.FS` により UI・コンパイラ・解析器・ランタイムを単一バイナリ **`gleam-ide.exe`** に統合（外部CDN通信不要・オフライン完全動作）。
- システムに `gleam` CLI・`erl`・`node` が存在する場合は実機ツールチェーンと自動連携し、未インストールの環境でも **Go製ネイティブ Gleam コンパイラ／トランスパイラ／BEAM アクターVM** がそのままコード解析・ビルド・実行・デバッグ・テストを完結させます。

### 2. JavaScript モード ⇄ BEAM モード シームレス切替
- 上部ツールバー（`⚡ BEAM Mode` / `🟨 JavaScript Mode`）、ステータスバー、または `Alt+T` で即時切替：
  - `gleam.toml` の `target = "erlang"` ⇄ `target = "javascript"` および `[javascript]` 設定（`nodejs` / `deno` / `bun`、`typescript_declarations`）を自動同期。
  - **ターゲット依存の静的診断 & クイックフィックス**:
    - `@external(erlang, ...)` / `@external(javascript, ...)`、`@target(...)`、`gleam/erlang/process`（BEAM専用）や `gleam/javascript/promise`（JS専用）の整合性をリアルタイム検証。
  - **リアルタイム変換コード・インスペクタ**:
    - 編集中の `.gleam` コードから生成される **JavaScript ES Module (`.mjs`)**、**TypeScript 型定義 (`.d.ts`)**、および **Erlang/OTP (`.erl`)** をリアルタイム横並びプレビュー・比較可能。
  - **ターゲット別ランタイム実行 & VM インスペクタ**:
    - **JavaScript モード**: `.mjs` にコンパイルし、システムの **Node.js**（または Deno / Bun）で直接実行（JS FFI `.mjs` もネイティブ連携）。
    - **BEAM モード**: `.erl` 生成に加え、軽量プロセス（PID `<0.80.0>` 等）・Reductions・型付き `Subject` メッセージボックスの状態を **BEAM プロセスモニタ** で可視化。

### 3. 一般的なIDEが備える総合機能
- **マルチタブ & 分割コードエディタ**: Gleam / Erlang / JS / TypeScript / TOML シンタックスハイライト、ガター行番号、インライン波線エラー表示、パンくずリスト、Canvas コードミニマップ、分割ビュー、自動インデント、括弧自動補完、行コメント切替 (`Ctrl+/`)。
- **言語インテリジェンス (LSP相当機能)**:
  - コンテキスト認識オートコンプリート (`Ctrl+Space` / `.` 入力時自動ポップアップ + スニペット)
  - 型推論シグネチャ & ドキュメント (`///`) ホバーカード
  - 定義へ移動 (`F12` / `Ctrl+Click`)、すべての参照を検索 (`Shift+F12`)
  - クロスファイル・シンボル名変更リファクタリング (`F2`)
  - 網羅性チェック (`case` パターン漏れ検出) & ワンクリック・クイックフィックス (`💡`)
  - Gleam コードフォーマッター (`Shift+Alt+F` / Format on Save)
  - アウトライン & 全関数クロス・ターゲット互換性マトリクス
- **インタラクティブ・ステップデバッガ**: ガタークリックでのブレークポイント設定、Step Over (`F10`) / Step Into (`F11`) / Step Out (`Shift+F11`) / Continue (`F5`)、コールスタック表示、ローカル変数・ADTインスペクタ、Watch式 / デバッグコンソール評価。
- **統合テストランナー (`gleeunit` 互換)**: `test/**/*_test.gleam` の自動検出、単体テスト実行、および **「⚖ JS / BEAM 両ターゲット比較テスト」** 機能。
- **対話型 Gleam REPL & 統合ターミナル**: 式・`let`・パイプラインを現在のターゲットで即時評価できる Gleam REPL と、PowerShell + `gleam` CLI エミュレータ付き統合ターミナル。
- **ワークスペース全文検索・一括置換 (`Ctrl+Shift+F`)**: 正規表現・大文字小文字区別・ファイルグロブ対応。
- **Git ソース管理統合**: `git init`、Stage / Unstage、カラー Unified Diff ビューア、コミット、ブランチ作成・切替、コミット履歴表示。
- **Hex パッケージマネージャ**: `gleam.toml` 依存関係の追加・削除、ターゲット対応タグ付きカタログ検索。
- **コマンドパレット (`Ctrl+Shift+P`) / クイックファイルオープン (`Ctrl+P`) / 4種のカラーテーマ (`Lucy Dark`, `One Dark`, `Catppuccin`, `GitHub Light`)**。

---

## 起動方法（Windows ネイティブデスクトップアプリ）

エクスプローラーで **`gleam-ide.exe` をダブルクリック**（または下記コマンドを実行）すると、黒いコマンドプロンプト画面や外部ブラウザを開かず、**独立した Windows ネイティブデスクトップウィンドウ（Win32 + WebView2 内蔵）** としてローカル起動します。ウィンドウを閉じるとプロセスも自動終了します。

```powershell
# Windows デスクトップアプリとして起動 (デフォルトで ./demo_project を開きます)
.\gleam-ide.exe

# 任意のプロジェクトフォルダを指定して起動
.\gleam-ide.exe --workspace C:\path\to\your_gleam_project
```

### ソースからのビルド & テスト

```powershell
go test ./... -v
go build -ldflags "-H=windowsgui" -o gleam-ide.exe ./cmd/gleam-ide
```
