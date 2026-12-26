package toolchain

// HexModuleDoc documents an exported Gleam module and its key API signatures within a Hex package.
type HexModuleDoc struct {
	Path        string   `json:"path"`
	Description string   `json:"description"`
	Signatures  []string `json:"signatures"`
}

// HexReleaseNote documents a version entry in a Hex package's changelog.
type HexReleaseNote struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Changes []string `json:"changes"`
}

// HexPackage represents a richly documented Gleam Hex.pm package for the VS Code-style Extensions Marketplace UI.
type HexPackage struct {
	Name          string           `json:"name"`
	DisplayName   string           `json:"displayName"`
	Version       string           `json:"version"`
	Constraint    string           `json:"constraint"`
	Publisher     string           `json:"publisher"`
	Verified      bool             `json:"verified"`
	Downloads     string           `json:"downloads"`
	Rating        string           `json:"rating"`
	License       string           `json:"license"`
	GleamVersion  string           `json:"gleamVersion"`
	Repository    string           `json:"repository"`
	HexURL        string           `json:"hexUrl"`
	TargetSupport string           `json:"targetSupport"` // "universal", "erlang", "javascript"
	TargetNotes   string           `json:"targetNotes"`
	Category      string           `json:"category"`
	Tags          []string         `json:"tags"`
	IconGlyph     string           `json:"iconGlyph"`
	IconColor     string           `json:"iconColor"`
	Description   string           `json:"description"` // concise summary for sidebar card
	Overview      string           `json:"overview"`    // multi-paragraph thorough explanation
	Features      []string         `json:"features"`
	PrimaryImport string           `json:"primaryImport"`
	Modules       []HexModuleDoc   `json:"modules"`
	ExampleTitle  string           `json:"exampleTitle"`
	ExampleCode   string           `json:"exampleCode"`
	PackageDeps   []string         `json:"packageDeps"`
	Changelog     []HexReleaseNote `json:"changelog"`
}

// BuiltinHexCatalog returns a rich 20-package Gleam Hex.pm marketplace catalog with comprehensive Japanese documentation.
func BuiltinHexCatalog() []HexPackage {
	return []HexPackage{
		{
			Name:          "gleam_stdlib",
			DisplayName:   "Gleam Standard Library",
			Version:       "0.52.0",
			Constraint:    ">= 0.44.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "3.8M",
			Rating:        "5.0",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/gleam-lang/stdlib",
			HexURL:        "https://hex.pm/packages/gleam_stdlib",
			TargetSupport: "universal",
			TargetNotes:   "BEAM (Erlang/OTP) と JavaScript (Node.js / Deno / Bun / Browser) の両ターゲットで100%同一のセマンティクスで動作します。",
			Category:      "Core / 標準ライブラリ",
			Tags:          []string{"stdlib", "core", "collections", "io", "result", "option"},
			IconGlyph:     "✦",
			IconColor:     "#3b5998",
			Description:   "すべての Gleam プロジェクトの基盤となる公式標準ライブラリ（List / Dict / Result / Option / String / IO 等）。",
			Overview: "gleam_stdlib は Gleam 公式チームが開発・保守するコア標準ライブラリです。すべての新規 Gleam プロジェクトに標準で含まれ、不変データ構造（List・Dict・Set）、エラーハンドリング（Result・Option）、文字列・数値操作、動的データ検証（Dynamic）、標準入出力（io）を提供します。\n\n内部実装はターゲットごとに最適化されており、BEAM モードでは Erlang VM の高速組み込み関数（BIF）、JavaScript モードでは V8 / モダン JS エンジン向けに最適化された ES Modules ランタイムへコンパイルされます。",
			Features: []string{
				"不変コレクション操作: gleam/list, gleam/dict, gleam/set, gleam/queue",
				"型安全なエラー・欠損値処理: gleam/result（use 構文との組み合わせに最適）, gleam/option",
				"Unicode グラフェム対応の文字列処理（gleam/string）と数値演算（gleam/int, gleam/float）",
				"外部データの段階的デコードを支える gleam/dynamic とソート比較 gleam/order",
				"BEAM・JavaScript 両ターゲットで完全に一致する動作保証",
			},
			PrimaryImport: "import gleam/list",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/list",
					Description: "単方向連結リストに対する変換・フィルタ・畳み込み・検索関数群。",
					Signatures: []string{
						"pub fn map(list: List(a), with fun: fn(a) -> b) -> List(b)",
						"pub fn filter(list: List(a), keeping predicate: fn(a) -> Bool) -> List(a)",
						"pub fn fold(over list: List(a), from initial: acc, with fun: fn(acc, a) -> acc) -> acc",
					},
				},
				{
					Path:        "gleam/result",
					Description: "失敗しうる計算 Result(ok, err) の連鎖・変換ユーティリティ。",
					Signatures: []string{
						"pub fn try(result: Result(a, e), apply fun: fn(a) -> Result(b, e)) -> Result(b, e)",
						"pub fn map(over result: Result(a, e), with fun: fn(a) -> b) -> Result(b, e)",
						"pub fn unwrap(result: Result(a, e), or default: a) -> a",
					},
				},
				{
					Path:        "gleam/dict",
					Description: "任意の型をキーに取れる不変ハッシュマップ辞書。",
					Signatures: []string{
						"pub fn new() -> Dict(key, value)",
						"pub fn insert(into dict: Dict(k, v), for key: k, insert value: v) -> Dict(k, v)",
						"pub fn get(from dict: Dict(k, v), get key: k) -> Result(v, Nil)",
					},
				},
			},
			ExampleTitle: "パイプラインと use 式を組み合わせた標準ライブラリ活用例",
			ExampleCode: `import gleam/dict
import gleam/int
import gleam/io
import gleam/list
import gleam/result

pub fn parse_and_total(inputs: List(String)) -> Result(Int, Nil) {
  use first <- result.try(list.first(inputs))
  use bonus <- result.try(int.parse(first))

  let sum =
    inputs
    |> list.map(fn(s) { result.unwrap(int.parse(s), 0) })
    |> int.sum

  Ok(sum + bonus)
}

pub fn main() {
  let cache = dict.from_list([#("gleam", 100), #("beam", 95)])
  io.println("Entries: " <> int.to_string(dict.size(cache)))
}
`,
			PackageDeps: []string{},
			Changelog: []HexReleaseNote{
				{Version: "0.52.0", Date: "2026-09", Changes: []string{"string.pad_start / pad_end の高速化", "dict.combine のメモリ割り当て削減"}},
				{Version: "0.50.0", Date: "2026-05", Changes: []string{"float.modulo と int.random のエッジケース改善"}},
			},
		},
		{
			Name:          "gleeunit",
			DisplayName:   "Gleeunit Test Framework",
			Version:       "1.3.0",
			Constraint:    ">= 1.0.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "2.9M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.0.0",
			Repository:    "https://github.com/lpil/gleeunit",
			HexURL:        "https://hex.pm/packages/gleeunit",
			TargetSupport: "universal",
			TargetNotes:   "BEAM モードでは Erlang の EUnit ランナー上で並列実行され、JavaScript モードでは Node.js / Deno / Bun 上で async 対応テストランナーとして動作します。",
			Category:      "Testing / テスト",
			Tags:          []string{"test", "unit-test", "assertions", "eunit"},
			IconGlyph:     "🧪",
			IconColor:     "#2e6b4e",
			Description:   "BEAM と JavaScript の両方で動作する Gleam 標準ユニットテストフレームワーク。",
			Overview: "gleeunit は `gleam test` コマンドおよび本 IDE の「テストランナー」パネルと直結する公式ユニットテストフレームワークです。`test/` ディレクトリ配下の `*_test.gleam` モジュール内にある `pub fn *_test()` 関数を自動検出し、設定不要でテストを実行します。\n\n付属の `gleeunit/should` モジュールを使うことで、値の構造的等価比較だけでなく、`Result` の `Ok` / `Error` 検証や `Option` の `Some` / `None` 取り出しを簡潔に記述できます。",
			Features: []string{
				"ゼロ設定で test/**/*_test.gleam 内の *_test() 関数を自動検出・実行",
				"should.be_ok / should.be_some はアサーション成功時に中身を取り出して返却し後続検証が容易",
				"カスタム ADT・リスト・タプル・Dict の深い構造比較（should.equal）",
				"本 IDE の「⚖ JS / BEAM 両ターゲット比較テスト」に完全対応",
			},
			PrimaryImport: "import gleeunit/should",
			Modules: []HexModuleDoc{
				{
					Path:        "gleeunit",
					Description: "テストスイート起動エントリポイント。",
					Signatures:  []string{"pub fn main() -> Nil"},
				},
				{
					Path:        "gleeunit/should",
					Description: "表現力の高いテスト用アサーション関数群。",
					Signatures: []string{
						"pub fn equal(actual: t, expected: t) -> Nil",
						"pub fn be_ok(result: Result(a, e)) -> a",
						"pub fn be_error(result: Result(a, e)) -> e",
						"pub fn be_true(actual: Bool) -> Nil",
					},
				},
			},
			ExampleTitle: "Result のアンラップを伴うユニットテスト記述例",
			ExampleCode: `import gleam/int
import gleeunit
import gleeunit/should

pub fn main() {
  gleeunit.main()
}

pub fn parse_integer_ok_test() {
  let parsed =
    int.parse("2026")
    |> should.be_ok

  should.equal(parsed * 2, 4052)
}

pub fn parse_integer_err_test() {
  int.parse("invalid")
  |> should.be_error
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.3.0", Date: "2026-06", Changes: []string{"Deno / Bun ランタイムでのテスト検出高速化", "アサーション失敗時の Diff 出力改善"}},
			},
		},
		{
			Name:          "gleam_json",
			DisplayName:   "Gleam JSON",
			Version:       "2.3.0",
			Constraint:    ">= 2.0.0 and < 3.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "1.9M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/gleam-lang/json",
			HexURL:        "https://hex.pm/packages/gleam_json",
			TargetSupport: "universal",
			TargetNotes:   "BEAM では OTP 標準の高速ネイティブ `json` モジュール（OTP 27+）を利用し、JavaScript では V8 ネイティブの `JSON.parse` / `JSON.stringify` に直接バインドされます。",
			Category:      "Serialization / JSON",
			Tags:          []string{"json", "parser", "encoder", "decoder", "rest-api"},
			IconGlyph:     "{ }",
			IconColor:     "#7a5c29",
			Description:   "高速・型安全な公式 JSON エンコーダ＆動的デコーダライブラリ。",
			Overview: "gleam_json は REST API 通信、設定ファイル読み込み、フロントエンド／バックエンド間のデータ受け渡しに不可欠な公式 JSON ライブラリです。Gleam には実行時リフレクションが存在しないため、明示的かつ合成可能なデコーダ／エンコーダ関数によって100%の型安全性を保証します。\n\n不正な JSON ペイロードを受け取った場合も例外クラッシュせず、どのフィールドパスで型不一致が起きたかを詳細な `DecodeError` として `Result` で返却します。",
			Features: []string{
				"BEAM のネイティブ BIF と JS の JSON.parse を使うゼロオーバーヘッドなパース性能",
				"object / array / string / int / float / bool / nullable を自在に組み立てる宣言的エンコーダ",
				"ネストしたオブジェクトや配列のエラー位置を正確に特定する DecodeError",
				"BEAM StringBuilder（iodata）直接出力によりHTTPレスポンス生成時のコピーを最小化",
			},
			PrimaryImport: "import gleam/json",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/json",
					Description: "JSON 文字列へのシリアライズおよびデコーダ実行 API。",
					Signatures: []string{
						"pub fn to_string(json: Json) -> String",
						"pub fn object(entries: List(#(String, Json))) -> Json",
						"pub fn array(from entries: List(a), of inner_type: fn(a) -> Json) -> Json",
						"pub fn parse(from json: String, using decoder: Decoder(t)) -> Result(t, DecodeError)",
					},
				},
			},
			ExampleTitle: "カスタム型の JSON エンコード例",
			ExampleCode: `import gleam/io
import gleam/json

pub type Account {
  Account(id: Int, username: String, active: Bool)
}

pub fn encode_account(acc: Account) -> String {
  json.object([
    #("id", json.int(acc.id)),
    #("username", json.string(acc.username)),
    #("active", json.bool(acc.active)),
  ])
  |> json.to_string
}

pub fn main() {
  let payload = encode_account(Account(id: 7, username: "lucy", active: True))
  io.println(payload)
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "2.3.0", Date: "2026-08", Changes: []string{"gleam/dynamic/decode 新デコーダ API サポート", "Erlang OTP 27 ネイティブ json BIF 統合"}},
			},
		},
		{
			Name:          "gleam_http",
			DisplayName:   "Gleam HTTP Types",
			Version:       "3.7.2",
			Constraint:    ">= 3.7.0 and < 4.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "1.7M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.1.0",
			Repository:    "https://github.com/gleam-lang/http",
			HexURL:        "https://hex.pm/packages/gleam_http",
			TargetSupport: "universal",
			TargetNotes:   "純粋な Gleam で記述されているため、BEAM サーバー（Wisp / Mist）でも JavaScript クライアント（Fetch / Service Worker）でも共通の Request / Response 型を共有できます。",
			Category:      "Web / HTTP",
			Tags:          []string{"http", "request", "response", "cookie", "headers", "uri"},
			IconGlyph:     "🌐",
			IconColor:     "#2b5b84",
			Description:   "Web サーバーと HTTP クライアント間で共有される標準 Request / Response / Header / Cookie 型定義。",
			Overview: "gleam_http は Gleam の Web エコシステム全体の共通語彙となるパッケージです。特定の HTTP サーバーやクライアント実装に縛られない純粋なデータ型 `Request(body)` と `Response(body)` を定義しているため、ミドルウェア・認証・ルーティング・API クライアントを高い再利用性で構築できます。\n\nWisp、Mist、gleam_fetch、gleam_httpc などの主要ライブラリがすべてこのパッケージの型を採用しています。",
			Features: []string{
				"ボディ型をジェネリックに扱える Request(body) / Response(body) 型",
				"HTTP メソッド（Get, Post, Put, Patch, Delete...）の網羅的カスタム型",
				"URL パスをパターンマッチしやすいセグメントリストに変換する request.path_segments",
				"RFC 準拠の Cookie パース・Set-Cookie 属性構築および Multipart フォーム解析",
			},
			PrimaryImport: "import gleam/http/request",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/http/request",
					Description: "HTTP リクエストの構築・URL解析・ヘッダー読み書き。",
					Signatures: []string{
						"pub fn to(url: String) -> Result(Request(String), Nil)",
						"pub fn path_segments(request: Request(body)) -> List(String)",
						"pub fn set_header(req: Request(a), key: String, value: String) -> Request(a)",
					},
				},
				{
					Path:        "gleam/http/response",
					Description: "HTTP レスポンスのステータス・ヘッダー・ボディ操作。",
					Signatures: []string{
						"pub fn new(status: Int) -> Response(String)",
						"pub fn set_body(resp: Response(old), body: new) -> Response(new)",
					},
				},
			},
			ExampleTitle: "URL パスセグメントによる型安全なルーティング分岐",
			ExampleCode: `import gleam/http.{Get, Post}
import gleam/http/request.{type Request}
import gleam/http/response.{type Response}

pub fn route(req: Request(String)) -> Response(String) {
  case req.method, request.path_segments(req) {
    Get, ["api", "health"] ->
      response.new(200) |> response.set_body("{\"status\":\"ok\"}")
    Post, ["api", "users", user_id] ->
      response.new(201) |> response.set_body("Created: " <> user_id)
    _, _ ->
      response.new(404) |> response.set_body("Not Found")
  }
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "3.7.2", Date: "2026-04", Changes: []string{"Cookie SameSite=None / Partitioned 属性サポート"}},
			},
		},
		{
			Name:          "wisp",
			DisplayName:   "Wisp Web Framework",
			Version:       "1.6.0",
			Constraint:    ">= 1.4.0 and < 2.0.0",
			Publisher:     "gleam-wisp",
			Verified:      true,
			Downloads:     "640K",
			Rating:        "5.0",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/gleam-wisp/wisp",
			HexURL:        "https://hex.pm/packages/wisp",
			TargetSupport: "erlang",
			TargetNotes:   "BEAM (Erlang/OTP) 専用パッケージです。Mist などの BEAM HTTP サーバー上で1リクエスト＝1軽量プロセスとして高並行・耐障害に動作します。",
			Category:      "Web / BEAM フレームワーク",
			Tags:          []string{"web", "framework", "backend", "rest", "middleware", "beam"},
			IconGlyph:     "⚡",
			IconColor:     "#5c3d7a",
			Description:   "BEAM VM の高並行性と Gleam の `use` 構文を活かした実用的フル機能 Web フレームワーク。",
			Overview: "Wisp は Gleam 作者 Louis Pilfold 氏によって設計された、BEAM ターゲット向けの代表的な Web アプリケーションフレームワークです。複雑なマクロや暗黙のグローバル状態を一切排除し、Gleam のパターンマッチングによるルーティングと `use` 式によるミドルウェア合成だけで明快なサーバーコードを書けるのが最大の特長です。\n\nJSON パース、フォーム・ファイルアップロード処理、署名付き Cookie、静的ファイル配信、構造化ロギング、クラッシュリカバリを標準搭載しています。",
			Features: []string{
				"use <- wisp.require_method(req, Post) のようなフラットで読みやすいミドルウェア連鎖",
				"リストのパターンマッチングを活用した型安全な URL ルーティング",
				"大容量ファイルアップロードの一時ファイルストリーミングと自動クリーンアップ",
				"リクエスト単位でクラッシュを隔離し 500 レスポンスへ安全に変換する BEAM 耐障害設計",
			},
			PrimaryImport: "import wisp",
			Modules: []HexModuleDoc{
				{
					Path:        "wisp",
					Description: "リクエスト処理・ミドルウェア・レスポンスヘルパー一式。",
					Signatures: []string{
						"pub fn ok() -> Response",
						"pub fn json_response(body: StringTree, status: Int) -> Response",
						"pub fn require_json(req: Request, next: fn(Dynamic) -> Response) -> Response",
						"pub fn serve_static(req: Request, under prefix: String, from dir: String, next: fn() -> Response) -> Response",
					},
				},
			},
			ExampleTitle: "Wisp の use ミドルウェアとパターンマッチルーティング",
			ExampleCode: `import gleam/http.{Get, Post}
import wisp.{type Request, type Response}

pub fn handle_request(req: Request) -> Response {
  use req <- app_middleware(req)

  case wisp.path_segments(req) {
    [] -> wisp.html_response("<h1>Welcome to Wisp!</h1>", 200)
    ["items", id] -> show_item(req, id)
    _ -> wisp.not_found()
  }
}

fn app_middleware(req: Request, next: fn(Request) -> Response) -> Response {
  use <- wisp.log_request(req)
  use <- wisp.rescue_crashes
  next(req)
}

fn show_item(req: Request, id: String) -> Response {
  use <- wisp.require_method(req, Get)
  wisp.html_response("Item #" <> id, 200)
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_http", "gleam_erlang", "gleam_crypto", "gleam_json"},
			Changelog: []HexReleaseNote{
				{Version: "1.6.0", Date: "2026-09", Changes: []string{"wisp/testing テストヘルパーの拡充", "署名付き暗号化 Cookie のローテーション対応"}},
			},
		},
		{
			Name:          "mist",
			DisplayName:   "Mist HTTP & WebSocket Server",
			Version:       "4.0.5",
			Constraint:    ">= 4.0.0 and < 5.0.0",
			Publisher:     "rawhat",
			Verified:      true,
			Downloads:     "710K",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/rawhat/mist",
			HexURL:        "https://hex.pm/packages/mist",
			TargetSupport: "erlang",
			TargetNotes:   "BEAM (Erlang/OTP) 専用です。OTP スーパーバイザツリーに直接組み込める純 Gleam 製マルチプロセス TCP / TLS / HTTP / WebSocket サーバーです。",
			Category:      "Web / BEAM サーバー",
			Tags:          []string{"http-server", "websocket", "sse", "beam", "otp", "tls"},
			IconGlyph:     "🌊",
			IconColor:     "#235d72",
			Description:   "HTTP/1.1・WebSocket・Server-Sent Events (SSE) を備えた純 Gleam 製高速 BEAM サーバー。",
			Overview: "Mist は BEAM VM 上で動作する軽量・高スループットな純 Gleam 製 HTTP & WebSocket サーバーです。Wisp フレームワークの標準ランタイムサーバーとして広く使われているほか、単体でも双方向 WebSocket アクター通信や Server-Sent Events (SSE) ストリーミング、チャンク転送、ファイルゼロコピー送信（sendfile）を強力にサポートします。",
			Features: []string{
				"各 WebSocket 接続が独立した型付き OTP アクターとして動作し PubSub 配信が容易",
				"Server-Sent Events (SSE) ストリーミングおよび大容量ファイルのゼロコピー送信",
				"OTP Supervisor ツリーにそのまま登録可能な child specification を提供",
				"IPv4 / IPv6 デュアルスタックおよび TLS (HTTPS) ネイティブ対応",
			},
			PrimaryImport: "import mist",
			Modules: []HexModuleDoc{
				{
					Path:        "mist",
					Description: "HTTP サーバービルダー・WebSocket アップグレード・SSE ストリーム API。",
					Signatures: []string{
						"pub fn new(handler: fn(Request(Connection)) -> Response(ResponseData)) -> Builder",
						"pub fn port(builder: Builder, port: Int) -> Builder",
						"pub fn start_http(builder: Builder) -> Result(Subject(SupervisorMessage), StartError)",
						"pub fn websocket(request: Request(Connection), handler: ..., on_init: ..., on_close: ...) -> Response(ResponseData)",
					},
				},
			},
			ExampleTitle: "Mist によるスタンドアロン BEAM HTTP サーバー起動",
			ExampleCode: `import gleam/bytes_tree
import gleam/erlang/process
import gleam/http/request.{type Request}
import gleam/http/response.{type Response}
import mist.{type Connection, type ResponseData}

pub fn main() {
  let assert Ok(_) =
    fn(_req: Request(Connection)) -> Response(ResponseData) {
      response.new(200)
      |> response.set_body(mist.Bytes(bytes_tree.from_string("Hello from Mist on BEAM!")))
    }
    |> mist.new
    |> mist.port(8080)
    |> mist.start_http

  process.sleep_forever()
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_http", "gleam_erlang", "gleam_otp"},
			Changelog: []HexReleaseNote{
				{Version: "4.0.5", Date: "2026-08", Changes: []string{"WebSocket カスタム Selector メッセージ購読のレイテンシ改善"}},
			},
		},
		{
			Name:          "lustre",
			DisplayName:   "Lustre Reactive UI Framework",
			Version:       "4.6.3",
			Constraint:    ">= 4.5.0 and < 5.0.0",
			Publisher:     "lustre-labs",
			Verified:      true,
			Downloads:     "590K",
			Rating:        "5.0",
			License:       "MIT",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/lustre-labs/lustre",
			HexURL:        "https://hex.pm/packages/lustre",
			TargetSupport: "universal",
			TargetNotes:   "JavaScript モードではブラウザ仮想 DOM 上でインタラクティブな SPA / Web Components として動作し、BEAM モードでは高速な SSR（サーバーサイド HTML レンダリング）や LiveView 風 Server Components として動作します！",
			Category:      "Frontend / UI フレームワーク",
			Tags:          []string{"frontend", "spa", "ssr", "elm-architecture", "vdom", "html", "ui"},
			IconGlyph:     "✨",
			IconColor:     "#7c4368",
			Description:   "Elm アーキテクチャを採用した Gleam 最大のフロントエンド SPA & BEAM SSR フルスタック UI フレームワーク。",
			Overview: "Lustre は Gleam でフロントエンド SPA やフルスタック Web UI を構築するためのフラッグシップフレームワークです。Elm アーキテクチャ（Model - Update - View - Effect）をベースにしており、状態遷移がすべて純粋関数とカスタム型のパターンマッチングで表現されるため、実行時 UI クラッシュがほぼ起きない堅牢なフロントエンドを構築できます。\n\n本 IDE のように JavaScript モードと BEAM モードを切り替えられる環境と特に相性が良く、同じ View コンポーネントコードを JavaScript モードではクライアント仮想 DOM、BEAM モードではサーバーサイド HTML 出力（SSR）にそのまま共用できます。",
			Features: []string{
				"Model / Msg / update / view の単方向データフローによる予測可能な状態管理",
				"型安全な HTML / SVG テンプレート関数（lustre/element/html, lustre/attribute, lustre/event）",
				"非同期 HTTP 通信やタイマーなどの副作用を宣言的に扱う lustre/effect",
				"Web Components としての書き出しや BEAM 上の Server Components に両対応",
			},
			PrimaryImport: "import lustre",
			Modules: []HexModuleDoc{
				{
					Path:        "lustre",
					Description: "アプリケーション構築（simple / application）と DOM マウント。",
					Signatures: []string{
						"pub fn simple(init: fn(flags) -> model, update: fn(model, msg) -> model, view: fn(model) -> Element(msg)) -> App(flags, model, msg)",
						"pub fn start(app: App(Nil, model, msg), onto selector: String, with flags: Nil) -> Result( fn(Action(msg, a)) -> Nil, Error )",
					},
				},
				{
					Path:        "lustre/element/html",
					Description: "型付き HTML 要素コンストラクタ（div, button, input, h1, p...）。",
					Signatures: []string{
						"pub fn div(attrs: List(Attribute(msg)), children: List(Element(msg))) -> Element(msg)",
						"pub fn button(attrs: List(Attribute(msg)), children: List(Element(msg))) -> Element(msg)",
						"pub fn text(content: String) -> Element(msg)",
					},
				},
			},
			ExampleTitle: "Lustre によるカウンター UI (Model-Update-View)",
			ExampleCode: `import gleam/int
import lustre
import lustre/element.{type Element}
import lustre/element/html
import lustre/event

pub type Msg {
  Increment
  Decrement
}

pub fn init(_flags) -> Int {
  0
}

pub fn update(count: Int, msg: Msg) -> Int {
  case msg {
    Increment -> count + 1
    Decrement -> count - 1
  }
}

pub fn view(count: Int) -> Element(Msg) {
  html.div([], [
    html.button([event.on_click(Decrement)], [html.text("-")]),
    html.span([], [html.text(" Count: " <> int.to_string(count) <> " ")]),
    html.button([event.on_click(Increment)], [html.text("+")]),
  ])
}

pub fn main() {
  let app = lustre.simple(init, update, view)
  let assert Ok(_) = lustre.start(app, "#app", Nil)
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_json"},
			Changelog: []HexReleaseNote{
				{Version: "4.6.3", Date: "2026-10", Changes: []string{"仮想 DOM Keyed リスト差分の高速化", "Server Component WebSocket トランスポート改善"}},
			},
		},
		{
			Name:          "gleam_erlang",
			DisplayName:   "Gleam Erlang / BEAM Runtime",
			Version:       "0.33.0",
			Constraint:    ">= 0.28.0 and < 1.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "1.6M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.2.0",
			Repository:    "https://github.com/gleam-lang/erlang",
			HexURL:        "https://hex.pm/packages/gleam_erlang",
			TargetSupport: "erlang",
			TargetNotes:   "BEAM (Erlang/OTP) モード専用です。本 IDE では BEAM モード選択時に内蔵 BEAM ランタイムおよびプロセスモニタと直接連携します。",
			Category:      "BEAM / OTP 並行処理",
			Tags:          []string{"beam", "erlang", "process", "concurrency", "actor", "subject"},
			IconGlyph:     "⚙",
			IconColor:     "#6a3d58",
			Description:   "BEAM 軽量プロセス生成、型付き Subject メッセージ送受信、Selector 多重待ち受けを提供する公式パッケージ。",
			Overview: "gleam_erlang は Erlang / BEAM 仮想マシンの最大の魅力である「数百万単位の軽量プロセス並行処理」に、Gleam の静的型安全性を与えるコアパッケージです。\n\n生の Erlang では任意のプロセス PID に対してあらゆる型のメッセージを無制限に送信できてしまいますが、gleam_erlang は型付きメールボックスチャネルである `Subject(msg)` と多重待機 `Selector(payload)` を導入することで、コンパイル時にメッセージ型の整合性を保証します。",
			Features: []string{
				"数マイクロ秒で起動する軽量プロセス生成（process.start）とリンク監視",
				"送信可能なメッセージ型を静的に制約する Subject(msg) チャネル",
				"複数チャネルやタイムアウトを統合待機する Selector API",
				"OS 環境変数アクセスや Erlang Atom・Reference 相互運用機能",
			},
			PrimaryImport: "import gleam/erlang/process",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/erlang/process",
					Description: "軽量プロセス管理・PID・Subject 送受信・タイマー API。",
					Signatures: []string{
						"pub fn self() -> Pid",
						"pub fn start(running implementation: fn() -> anything, linked link: Bool) -> Pid",
						"pub fn new_subject() -> Subject(msg)",
						"pub fn send(subject: Subject(msg), message: msg) -> Nil",
						"pub fn receive(from subject: Subject(msg), within timeout_ms: Int) -> Result(msg, Nil)",
					},
				},
			},
			ExampleTitle: "BEAM 軽量ワーカープロセスと型付き Subject 通信",
			ExampleCode: `import gleam/erlang/process
import gleam/int
import gleam/io

pub fn main() {
  let inbox = process.new_subject()

  let _worker =
    process.start(fn() {
      process.send(inbox, 21 * 2)
    }, True)

  case process.receive(inbox, 500) {
    Ok(answer) -> io.println("Worker replied: " <> int.to_string(answer))
    Error(_) -> io.println("Timed out")
  }
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "0.33.0", Date: "2026-07", Changes: []string{"process.selecting_trapped_exits の型改善", "タイマーキャンセル API の追加"}},
			},
		},
		{
			Name:          "gleam_otp",
			DisplayName:   "Gleam OTP Actors & Supervisors",
			Version:       "0.16.0",
			Constraint:    ">= 0.12.0 and < 1.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "1.2M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.2.0",
			Repository:    "https://github.com/gleam-lang/otp",
			HexURL:        "https://hex.pm/packages/gleam_otp",
			TargetSupport: "erlang",
			TargetNotes:   "BEAM (Erlang/OTP) モード専用です。Erlang/Elixir の OTP スーパーバイザや sys デバッグプロトコルと完全な互換性を持ちます。",
			Category:      "BEAM / OTP 並行処理",
			Tags:          []string{"otp", "actor", "supervisor", "fault-tolerance", "gen_server"},
			IconGlyph:     "🛡",
			IconColor:     "#593b6e",
			Description:   "Erlang の gen_server / supervisor に相当する型安全な OTP Actor と自己修復スーパーバイザツリー。",
			Overview: "gleam_otp は、通信システム級の可用性で知られる Erlang/OTP（Open Telecom Platform）の設計原則「Let it crash（障害時は隔離して監督者が再起動する）」を Gleam で型安全に実現する公式パッケージです。\n\nステートフルな常駐プロセスを表す `gleam/otp/actor`（gen_server 互換）、異常終了した子アクターを自動再起動する `gleam/otp/static_supervisor`、および非同期バックグラウンド計算用の `gleam/otp/task` を備えています。",
			Features: []string{
				"状態型 state とメッセージ型 msg が静的に検査される OTP Actor ループ",
				"actor.call による型安全な同期リクエスト／レスポンス呼び出しとタイムアウト制御",
				"OneForOne / RestForOne 戦略を選べる自己修復 Supervisor ツリー",
				"Erlang 標準の observer / sys トレースツールとそのまま連携可能",
			},
			PrimaryImport: "import gleam/otp/actor",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/otp/actor",
					Description: "状態保持 OTP アクターの起動・メッセージハンドリング・同期呼び出し。",
					Signatures: []string{
						"pub fn start(state: s, loop: fn(msg, s) -> Next(msg, s)) -> Result(Subject(msg), StartError)",
						"pub fn continue(state: s) -> Next(msg, s)",
						"pub fn send(subject: Subject(msg), msg: msg) -> Nil",
						"pub fn call(subject: Subject(msg), make_request: fn(Subject(reply)) -> msg, timeout: Int) -> reply",
					},
				},
			},
			ExampleTitle: "状態を保持する型付き OTP カウンターアクター",
			ExampleCode: `import gleam/erlang/process.{type Subject}
import gleam/otp/actor

pub type CounterMsg {
  Add(Int)
  Get(reply_with: Subject(Int))
}

fn handle_msg(msg: CounterMsg, total: Int) -> actor.Next(CounterMsg, Int) {
  case msg {
    Add(delta) -> actor.continue(total + delta)
    Get(client) -> {
      process.send(client, total)
      actor.continue(total)
    }
  }
}

pub fn start_counter() -> Result(Subject(CounterMsg), actor.StartError) {
  actor.start(0, handle_msg)
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_erlang"},
			Changelog: []HexReleaseNote{
				{Version: "0.16.0", Date: "2026-08", Changes: []string{"static_supervisor ビルダー API の刷新"}},
			},
		},
		{
			Name:          "gleam_javascript",
			DisplayName:   "Gleam JavaScript Interop",
			Version:       "0.13.0",
			Constraint:    ">= 0.12.0 and < 1.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "820K",
			Rating:        "4.8",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.1.0",
			Repository:    "https://github.com/gleam-lang/javascript",
			HexURL:        "https://hex.pm/packages/gleam_javascript",
			TargetSupport: "javascript",
			TargetNotes:   "JavaScript モード（Node.js / Deno / Bun / Browser）専用です。BEAM モードに切り替えると本 IDE のターゲット静的診断が自動的に互換性警告を通知します。",
			Category:      "JavaScript / 非同期連携",
			Tags:          []string{"javascript", "promise", "async", "await", "array", "ffi"},
			IconGlyph:     "🟨",
			IconColor:     "#7a6923",
			Description:   "JavaScript の Promise（async/await）、連続メモリ Array、Map、Symbol を Gleam から型安全に扱う公式パッケージ。",
			Overview: "gleam_javascript は JavaScript モードで開発する際に、JS ランタイム固有の非同期 `Promise` やネイティブ連続配列 `Array` を Gleam らしく扱うための公式インターロップパッケージです。\n\n特に `gleam/javascript/promise` モジュールと Gleam の `use` 構文を組み合わせることで、TypeScript / JavaScript の `async / await` とまったく同じ感覚でコールバックネストのない非同期コードを書くことができます。",
			Features: []string{
				"use data <- promise.await(...) によるフラットな Promise 非同期チェーン",
				"Promise の reject 例外を Result(a, Dynamic) に安全に捕捉する promise.try_await",
				"O(1) インデックス参照が可能なネイティブ JS Array ラッパー（gleam/javascript/array）",
				"Node.js・Deno・Bun・ブラウザすべてで追加ポリフィル不要で動作",
			},
			PrimaryImport: "import gleam/javascript/promise",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/javascript/promise",
					Description: "JavaScript Promise の生成・変換・直列/並列待機。",
					Signatures: []string{
						"pub fn resolve(value: a) -> Promise(a)",
						"pub fn await(promise: Promise(a), callback: fn(a) -> Promise(b)) -> Promise(b)",
						"pub fn map(promise: Promise(a), callback: fn(a) -> b) -> Promise(b)",
					},
				},
				{
					Path:        "gleam/javascript/array",
					Description: "JavaScript ネイティブ Array と Gleam List の相互変換。",
					Signatures: []string{
						"pub fn from_list(list: List(a)) -> Array(a)",
						"pub fn to_list(array: Array(a)) -> List(a)",
						"pub fn size(array: Array(a)) -> Int",
					},
				},
			},
			ExampleTitle: "use 構文による JavaScript Promise (async/await) チェーン",
			ExampleCode: `import gleam/int
import gleam/io
import gleam/javascript/promise.{type Promise}

pub fn async_workflow() -> Promise(Int) {
  use a <- promise.await(promise.resolve(20))
  use b <- promise.await(promise.resolve(22))
  let total = a + b
  io.println("Async JS Promise sum = " <> int.to_string(total))
  promise.resolve(total)
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "0.13.0", Date: "2026-06", Changes: []string{"promise.await_list / promise.race の型推論強化"}},
			},
		},
		{
			Name:          "plinth",
			DisplayName:   "Plinth Browser & Node.js APIs",
			Version:       "0.6.1",
			Constraint:    ">= 0.5.0 and < 1.0.0",
			Publisher:     "Crowdhailer",
			Verified:      true,
			Downloads:     "310K",
			Rating:        "4.8",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.3.0",
			Repository:    "https://github.com/Crowdhailer/plinth",
			HexURL:        "https://hex.pm/packages/plinth",
			TargetSupport: "javascript",
			TargetNotes:   "JavaScript モード専用です。ブラウザ Web API（DOM / Storage / Canvas / Clipboard）と Node.js API（fs / process）の型付き FFI バインディングを提供します。",
			Category:      "JavaScript / Web & Node API",
			Tags:          []string{"dom", "browser", "nodejs", "web-api", "localstorage", "canvas"},
			IconGlyph:     "🧱",
			IconColor:     "#6b582c",
			Description:   "ブラウザ DOM・LocalStorage・Clipboard・Canvas および Node.js 標準 API への包括的 JavaScript バインディング集。",
			Overview: "Plinth は JavaScript ターゲットで手書きの `@external(javascript, ...)` FFI ファイルを毎回書かずに済むよう、Web 標準 API と Node.js ランタイム API を網羅的に型付けした定番バインディングパッケージです。\n\nブラウザ側の `window`, `document`, `localStorage`, `clipboard`, `crypto`, `Event` から、Node.js 側のコマンドライン引数やファイルシステムまで一貫した `Result` ベースの安全な API で呼び出せます。",
			Features: []string{
				"null / undefined 例外を Result(Element, Nil) に変換する安全な DOM クエリ",
				"Web Storage (localStorage / sessionStorage) と Clipboard 非同期読み書き",
				"ブラウザ Canvas 2D コンテキスト・Audio・Geolocation バインディング",
				"Node.js の process / fs モジュール連携",
			},
			PrimaryImport: "import plinth/browser/document",
			Modules: []HexModuleDoc{
				{
					Path:        "plinth/browser/document",
					Description: "ブラウザ DOM 要素の検索・作成・イベント登録。",
					Signatures: []string{
						"pub fn query_selector(selector: String) -> Result(Element, Nil)",
						"pub fn set_title(title: String) -> Nil",
					},
				},
				{
					Path:        "plinth/browser/storage",
					Description: "localStorage / sessionStorage へのキーバリュー保存。",
					Signatures: []string{
						"pub fn local() -> Result(Storage, Nil)",
						"pub fn get_item(storage: Storage, key: String) -> Result(String, Nil)",
						"pub fn set_item(storage: Storage, key: String, value: String) -> Result(Nil, Nil)",
					},
				},
			},
			ExampleTitle: "ブラウザ DOM 要素の安全な取得と LocalStorage 保存",
			ExampleCode: `import gleam/result
import plinth/browser/document
import plinth/browser/element
import plinth/browser/storage

pub fn save_and_render(note: String) -> Result(Nil, Nil) {
  use store <- result.try(storage.local())
  use _ <- result.try(storage.set_item(store, "draft_note", note))
  use banner <- result.try(document.query_selector("#status-banner"))
  element.set_inner_text(banner, "Saved: " <> note)
  Ok(Nil)
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_javascript"},
			Changelog: []HexReleaseNote{
				{Version: "0.6.1", Date: "2026-07", Changes: []string{"IntersectionObserver と ResizeObserver バインディングの追加"}},
			},
		},
		{
			Name:          "gleam_fetch",
			DisplayName:   "Gleam Fetch HTTP Client",
			Version:       "1.3.0",
			Constraint:    ">= 1.2.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "450K",
			Rating:        "4.8",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.2.0",
			Repository:    "https://github.com/gleam-lang/fetch",
			HexURL:        "https://hex.pm/packages/gleam_fetch",
			TargetSupport: "javascript",
			TargetNotes:   "JavaScript モード（Node.js 18+ / Deno / Bun / Cloudflare Workers / ブラウザ）の標準 `fetch()` API 上で動作します。",
			Category:      "Web / HTTP クライアント",
			Tags:          []string{"fetch", "http-client", "ajax", "cloudflare-workers", "javascript"},
			IconGlyph:     "📡",
			IconColor:     "#2a6478",
			Description:   "Web 標準の `fetch` API を使い Node.js・エッジランタイム・ブラウザで HTTP 通信を行う公式クライアント。",
			Overview: "gleam_fetch は `gleam_http` の `Request` 型をそのまま Web 標準 `fetch()` で送信し、非同期 `Promise(Result(Response, FetchError))` としてレスポンスを受け取る公式 HTTP クライアントです。ブラウザ SPA から Node.js v24、Deno、Cloudflare Workers まで単一コードで動作します。",
			Features: []string{
				"gleam_http の Request / Response 型とシームレスに統合",
				"テキスト・JSON・BitArray（バイナリ）ボディの段階的ストリーム読み取り",
				"ネットワーク障害やタイムアウトを FetchError 型として明示的にハンドリング",
			},
			PrimaryImport: "import gleam/fetch",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/fetch",
					Description: "HTTP リクエスト送信とレスポンスボディ読み出し。",
					Signatures: []string{
						"pub fn send(request: Request(String)) -> Promise(Result(FetchResponse, FetchError))",
						"pub fn read_text_body(response: FetchResponse) -> Promise(Result(Response(String), FetchError))",
					},
				},
			},
			ExampleTitle: "Fetch API による外部 JSON エンドポイント呼び出し",
			ExampleCode: `import gleam/fetch
import gleam/http/request
import gleam/javascript/promise.{type Promise}

pub fn fetch_status() -> Promise(Result(String, fetch.FetchError)) {
  let assert Ok(req) = request.to("https://api.example.com/health")
  use resp_res <- promise.await(fetch.send(req))
  case resp_res {
    Ok(raw_resp) -> {
      use text_res <- promise.await(fetch.read_text_body(raw_resp))
      case text_res {
        Ok(resp) -> promise.resolve(Ok(resp.body))
        Error(e) -> promise.resolve(Error(e))
      }
    }
    Error(e) -> promise.resolve(Error(e))
  }
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_http", "gleam_javascript"},
			Changelog: []HexReleaseNote{
				{Version: "1.3.0", Date: "2026-05", Changes: []string{"BitArray バイナリリクエスト送受信サポート"}},
			},
		},
		{
			Name:          "gleam_time",
			DisplayName:   "Gleam Time & Duration",
			Version:       "1.1.0",
			Constraint:    ">= 1.0.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "620K",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/gleam-lang/time",
			HexURL:        "https://hex.pm/packages/gleam_time",
			TargetSupport: "universal",
			TargetNotes:   "BEAM と JavaScript の双方でナノ秒精度の Timestamp / Duration 計算および RFC 3339 (ISO 8601) 変換をサポートします。",
			Category:      "Time / 日時処理",
			Tags:          []string{"time", "timestamp", "duration", "rfc3339", "calendar"},
			IconGlyph:     "⏱",
			IconColor:     "#3b636b",
			Description:   "UNIX タイムスタンプ、時間間隔（Duration）、カレンダー日付、RFC 3339 文字列を扱う公式日時パッケージ。",
			Overview: "gleam_time はタイムゾーンズレやうるう年バグを起こしやすい日時計算を、明確に分離された `Timestamp`（瞬間）・`Duration`（時間差）・`Calendar`（年月日・時分秒）の3つの概念で安全に扱う公式パッケージです。BEAM と JavaScript の両方で外部依存なしに動作します。",
			Features: []string{
				"現在時刻取得 timestamp.system_time() と単調増加タイマー計算",
				"RFC 3339 / ISO 8601 形式（2026-12-26T09:00:00Z）の厳密なパース＆フォーマット",
				"秒・ミリ秒・分・時間・日単位での安全な Duration 加減算",
			},
			PrimaryImport: "import gleam/time/timestamp",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/time/timestamp",
					Description: "エポック基準の瞬間時刻と RFC 3339 相互変換。",
					Signatures: []string{
						"pub fn system_time() -> Timestamp",
						"pub fn parse_rfc3339(input: String) -> Result(Timestamp, Nil)",
						"pub fn to_rfc3339(ts: Timestamp, offset: Duration) -> String",
						"pub fn add(ts: Timestamp, duration: Duration) -> Timestamp",
					},
				},
			},
			ExampleTitle: "現在時刻の取得と1時間後の RFC 3339 文字列生成",
			ExampleCode: `import gleam/io
import gleam/time/calendar
import gleam/time/duration
import gleam/time/timestamp

pub fn main() {
  let now = timestamp.system_time()
  let expires = timestamp.add(now, duration.hours(1))
  io.println("Expires at: " <> timestamp.to_rfc3339(expires, calendar.utc_offset))
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.1.0", Date: "2026-07", Changes: []string{"calendar.Date / TimeOfDay 比較ヘルパーの追加"}},
			},
		},
		{
			Name:          "gleam_crypto",
			DisplayName:   "Gleam Cryptography",
			Version:       "1.4.0",
			Constraint:    ">= 1.3.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "890K",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.1.0",
			Repository:    "https://github.com/gleam-lang/crypto",
			HexURL:        "https://hex.pm/packages/gleam_crypto",
			TargetSupport: "universal",
			TargetNotes:   "BEAM では Erlang の OpenSSL バインディング（`:crypto`）、JavaScript では Node.js `node:crypto` を使用します。",
			Category:      "Security / 暗号・署名",
			Tags:          []string{"crypto", "sha256", "hmac", "security", "signing", "random"},
			IconGlyph:     "🔐",
			IconColor:     "#4a5268",
			Description:   "SHA-256/512 ハッシュ、HMAC 署名、暗号論的乱数、タイミング攻撃耐性比較を提供する公式セキュリティライブラリ。",
			Overview: "gleam_crypto は Web アプリケーションのセッショントークン生成、Webhook の HMAC 署名検証、API キーのハッシュ化などに必要な暗号プリミティブを提供します。文字列比較時のサイドチャネル攻撃を防ぐ定数時間比較 `secure_compare` や署名付きメッセージ機能も標準搭載しています。",
			Features: []string{
				"SHA-224 / SHA-256 / SHA-384 / SHA-512 ハッシュ計算と HMAC 計算",
				"暗号論的に安全なランダムバイト列生成（strong_random_bytes）",
				"タイミング攻撃を防止する定数時間バイト列比較（secure_compare）",
				"改ざん検知可能な署名付きトークンの生成・検証（sign_message / verify_signed_message）",
			},
			PrimaryImport: "import gleam/crypto",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/crypto",
					Description: "ハッシュ・HMAC・乱数・メッセージ署名 API。",
					Signatures: []string{
						"pub fn hash(algorithm: HashAlgorithm, data: BitArray) -> BitArray",
						"pub fn hmac(data: BitArray, algorithm: HashAlgorithm, key: BitArray) -> BitArray",
						"pub fn strong_random_bytes(count: Int) -> BitArray",
						"pub fn secure_compare(left: BitArray, right: BitArray) -> Bool",
					},
				},
			},
			ExampleTitle: "SHA-256 HMAC 署名の生成と定数時間検証",
			ExampleCode: `import gleam/bit_array
import gleam/crypto.{Sha256}
import gleam/io

pub fn verify_webhook(payload: String, secret: String, expected_hex: String) -> Bool {
  let mac = crypto.hmac(<<payload:utf8>>, Sha256, <<secret:utf8>>)
  let actual_hex = bit_array.base16_encode(mac)
  crypto.secure_compare(<<actual_hex:utf8>>, <<expected_hex:utf8>>)
}

pub fn main() {
  let token = bit_array.base16_encode(crypto.strong_random_bytes(16))
  io.println("Token: " <> token)
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.4.0", Date: "2026-04", Changes: []string{"Deno / Bun での node:crypto 互換レイヤー最適化"}},
			},
		},
		{
			Name:          "gleam_regexp",
			DisplayName:   "Gleam Regular Expressions",
			Version:       "1.1.0",
			Constraint:    ">= 1.0.0 and < 2.0.0",
			Publisher:     "gleam-lang",
			Verified:      true,
			Downloads:     "740K",
			Rating:        "4.8",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.2.0",
			Repository:    "https://github.com/gleam-lang/regexp",
			HexURL:        "https://hex.pm/packages/gleam_regexp",
			TargetSupport: "universal",
			TargetNotes:   "BEAM（PCRE エンジン）と JavaScript（RegExp エンジン）の双方で共通の正規表現マッチ・キャプチャ・分割を行えます。",
			Category:      "Text / 正規表現",
			Tags:          []string{"regex", "regexp", "pattern", "string", "validation"},
			IconGlyph:     ".*",
			IconColor:     "#524a78",
			Description:   "名前付き・番号付きサブマッチ抽出、文字列分割、置換を備えたクロスプラットフォーム正規表現エンジン。",
			Overview: "gleam_regexp は Gleam 標準ライブラリから独立した公式正規表現パッケージです。不正な正規表現パターンをコンパイル時に `Result(Regexp, CompileError)` で安全に検証でき、キャプチャグループの一覧を `Option(String)` のリストとして型安全に取得できます。",
			Features: []string{
				"大文字小文字無視（caseless）や複数行（multi_line）オプション付きコンパイル",
				"サブキャプチャを Option(String) リストで返す regexp.scan",
				"正規表現による文字列分割（split）と一括置換（replace）",
			},
			PrimaryImport: "import gleam/regexp",
			Modules: []HexModuleDoc{
				{
					Path:        "gleam/regexp",
					Description: "正規表現のコンパイル・検証・スキャン・置換。",
					Signatures: []string{
						"pub fn from_string(pattern: String) -> Result(Regexp, CompileError)",
						"pub fn check(with regexp: Regexp, content: String) -> Bool",
						"pub fn scan(with regexp: Regexp, content: String) -> List(Match)",
						"pub fn replace(each regexp: Regexp, in string: String, with substitute: String) -> String",
					},
				},
			},
			ExampleTitle: "正規表現によるバージョン番号抽出",
			ExampleCode: `import gleam/io
import gleam/regexp

pub fn main() {
  let assert Ok(re) = regexp.from_string("v([0-9]+)\\.([0-9]+)")
  case regexp.check(with: re, content: "Release v1.6") {
    True -> io.println("Valid release tag!")
    False -> io.println("No tag found")
  }
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.1.0", Date: "2026-03", Changes: []string{"Unicode プロパティエスケープの互換性向上"}},
			},
		},
		{
			Name:          "pog",
			DisplayName:   "Pog PostgreSQL Client",
			Version:       "3.2.0",
			Constraint:    ">= 3.0.0 and < 4.0.0",
			Publisher:     "lpil",
			Verified:      true,
			Downloads:     "380K",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/lpil/pog",
			HexURL:        "https://hex.pm/packages/pog",
			TargetSupport: "erlang",
			TargetNotes:   "BEAM (Erlang/OTP) モード専用です。OTP コネクションプールを備え、Wisp バックエンドと組み合わせて最もよく使われる PostgreSQL ドライバです。",
			Category:      "Database / PostgreSQL",
			Tags:          []string{"postgres", "postgresql", "sql", "database", "pool", "beam"},
			IconGlyph:     "🐘",
			IconColor:     "#2e5275",
			Description:   "コネクションプール、プリペアドステートメント、トランザクションを備えた BEAM 向け定番 PostgreSQL クライアント。",
			Overview: "Pog は Gleam の BEAM バックエンド開発におけるデファクトスタンダードな PostgreSQL クライアントです。SQL インジェクションを完全に防ぐパラメータバインディング（`$1`, `$2`...）、OTP 管理下の高性能コネクションプール、ネストに強いトランザクションヘルパー、さらに `squirrel`（SQL から型安全な Gleam コードを自動生成するツール）とのネイティブ連携を備えています。",
			Features: []string{
				"OTP スーパーバイザ配下で動作する高速コネクションプーリング",
				"use tx <- pog.transaction(db) による自動コミット／ロールバック付きトランザクション",
				"PostgreSQL の制約違反エラーコードやタイムアウトを構造化 QueryError で取得",
				"DATABASE_URL 文字列からのワンライナー設定構築",
			},
			PrimaryImport: "import pog",
			Modules: []HexModuleDoc{
				{
					Path:        "pog",
					Description: "DB プール接続・パラメータ化 SQL 実行・トランザクション管理。",
					Signatures: []string{
						"pub fn url_config(database_url: String) -> Result(Config, Nil)",
						"pub fn connect(config: Config) -> Connection",
						"pub fn query(sql: String) -> Query(row)",
						"pub fn execute(query: Query(t), on db: Connection) -> Result(Returned(t), QueryError)",
					},
				},
			},
			ExampleTitle: "パラメータバインディングを用いた安全な PostgreSQL クエリ",
			ExampleCode: `import pog

pub fn insert_task(db: pog.Connection, title: String, points: Int) {
  "INSERT INTO tasks (title, points) VALUES ($1, $2)"
  |> pog.query
  |> pog.parameter(pog.text(title))
  |> pog.parameter(pog.int(points))
  |> pog.execute(db)
}
`,
			PackageDeps: []string{"gleam_stdlib", "gleam_erlang", "gleam_otp"},
			Changelog: []HexReleaseNote{
				{Version: "3.2.0", Date: "2026-09", Changes: []string{"UUID / JSONB / Timestamp カラム変換ヘルパー強化"}},
			},
		},
		{
			Name:          "birdie",
			DisplayName:   "Birdie Snapshot Testing",
			Version:       "1.2.4",
			Constraint:    ">= 1.2.0 and < 2.0.0",
			Publisher:     "giacomocavalieri",
			Verified:      true,
			Downloads:     "260K",
			Rating:        "5.0",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.2.0",
			Repository:    "https://github.com/giacomocavalieri/birdie",
			HexURL:        "https://hex.pm/packages/birdie",
			TargetSupport: "universal",
			TargetNotes:   "BEAM と JavaScript (Node.js / Deno / Bun) の両ターゲットでスナップショットテストと対話型レビューを実行できます。",
			Category:      "Testing / スナップショット",
			Tags:          []string{"snapshot", "testing", "diff", "review", "gleeunit"},
			IconGlyph:     "🐦",
			IconColor:     "#3b6959",
			Description:   "複雑な出力（HTML・JSON・AST・エラーメッセージ）を自動保存・差分比較できるスナップショットテストツール。",
			Overview: "Birdie は Gleam エコシステムで非常に人気の高いスナップショットテストライブラリです。手書きで長い期待値文字列を書く代わりに `birdie.snap(output, title: \"...\")` を呼ぶだけで `birdie_snapshots/` に期待値を保存し、次回以降のテスト実行時に自動で差分を検証します。コンパイラ出力や Lustre の HTML レンダリング結果、JSON レスポンスの回帰テストに最適です。",
			Features: []string{
				"gleeunit テスト関数内から 1 行呼ぶだけでスナップショット比較を実行",
				"わかりやすい行単位カラー Diff 表示で意図しない出力変更を即座に検知",
				"gleam run -m birdie で新規・変更スナップショットを対話的に承認・却下",
			},
			PrimaryImport: "import birdie",
			Modules: []HexModuleDoc{
				{
					Path:        "birdie",
					Description: "スナップショット検証および CLI レビューランナー。",
					Signatures: []string{
						"pub fn snap(content: String, title title: String) -> Nil",
						"pub fn main() -> Nil",
					},
				},
			},
			ExampleTitle: "HTML / JSON 出力のスナップショットテスト例",
			ExampleCode: `import birdie
import gleam/string

pub fn render_card_snapshot_test() {
  let rendered =
    ["<div class=\"card\">", "  <h2>Gleam IDE</h2>", "</div>"]
    |> string.join("\n")

  birdie.snap(from: rendered, title: "IDE welcome card HTML")
}
`,
			PackageDeps: []string{"gleam_stdlib", "filepath", "simplifile"},
			Changelog: []HexReleaseNote{
				{Version: "1.2.4", Date: "2026-06", Changes: []string{"Windows 改行コード（CRLF/LF）正規化の改善"}},
			},
		},
		{
			Name:          "simplifile",
			DisplayName:   "Simplifile File System",
			Version:       "2.2.0",
			Constraint:    ">= 2.0.0 and < 3.0.0",
			Publisher:     "bcpeinhardt",
			Verified:      true,
			Downloads:     "920K",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.1.0",
			Repository:    "https://github.com/bcpeinhardt/simplifile",
			HexURL:        "https://hex.pm/packages/simplifile",
			TargetSupport: "universal",
			TargetNotes:   "BEAM（Erlang `:file`）と JavaScript（Node.js / Deno / Bun の `node:fs`）の両方で完全に同じ API でファイル読み書きを行えます。",
			Category:      "System / ファイル操作",
			Tags:          []string{"filesystem", "file", "io", "directory", "cli"},
			IconGlyph:     "📁",
			IconColor:     "#5e553b",
			Description:   "BEAM と Node.js/Deno/Bun の両方で使えるクロスプラットフォームなファイル・ディレクトリ読み書きライブラリ。",
			Overview: "Simplifile は CLI ツール、静的サイトジェネレータ、ビルドスクリプト、サーバーアプリのファイル入出力を担う定番パッケージです。POSIX エラー（`Enoent`, `Eacces`, `Eexist` など）を Gleam の網羅的な `FileError` カスタム型として返却するため、例外のない堅牢なファイル処理を記述できます。",
			Features: []string{
				"UTF-8 テキスト（read / write / append）とバイナリ（read_bits / write_bits）両対応",
				"再帰的ディレクトリ作成（create_directory_all）と配下ファイル一覧走査（get_files）",
				"ファイルサイズ・更新日時・パーミッション取得（file_info）",
			},
			PrimaryImport: "import simplifile",
			Modules: []HexModuleDoc{
				{
					Path:        "simplifile",
					Description: "クロスプラットフォームな同期ファイルシステム CRUD API。",
					Signatures: []string{
						"pub fn read(from filepath: String) -> Result(String, FileError)",
						"pub fn write(to filepath: String, contents contents: String) -> Result(Nil, FileError)",
						"pub fn create_directory_all(dirpath: String) -> Result(Nil, FileError)",
						"pub fn get_files(in directory: String) -> Result(List(String), FileError)",
					},
				},
			},
			ExampleTitle: "設定ファイルの安全な読み込みとフォールバック作成",
			ExampleCode: `import gleam/io
import simplifile.{Enoent}

pub fn load_or_init_config(path: String) -> Result(String, simplifile.FileError) {
  case simplifile.read(from: path) {
    Ok(content) -> Ok(content)
    Error(Enoent) -> {
      let default_cfg = "mode = \"production\"\n"
      let _ = simplifile.write(to: path, contents: default_cfg)
      Ok(default_cfg)
    }
    Error(other) -> Error(other)
  }
}

pub fn main() {
  let _ = io.debug(load_or_init_config("./app.conf"))
}
`,
			PackageDeps: []string{"gleam_stdlib", "filepath"},
			Changelog: []HexReleaseNote{
				{Version: "2.2.0", Date: "2026-05", Changes: []string{"Windows シンボリックリンク判定とパスの正規化強化"}},
			},
		},
		{
			Name:          "filepath",
			DisplayName:   "Filepath Cross-OS Paths",
			Version:       "1.1.0",
			Constraint:    ">= 1.0.0 and < 2.0.0",
			Publisher:     "lpil",
			Verified:      true,
			Downloads:     "1.1M",
			Rating:        "4.9",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.0.0",
			Repository:    "https://github.com/lpil/filepath",
			HexURL:        "https://hex.pm/packages/filepath",
			TargetSupport: "universal",
			TargetNotes:   "純粋な Gleam 実装のため、Windows / macOS / Linux、BEAM / JavaScript 問わず動作します。",
			Category:      "System / パス操作",
			Tags:          []string{"path", "windows", "unix", "directory", "extension"},
			IconGlyph:     "🧭",
			IconColor:     "#465a6e",
			Description:   "Windows と Unix の両パス形式に対応した安全なファイルパス結合・拡張子抽出・ディレクトリトラバーサル防止ライブラリ。",
			Overview: "filepath は OS ごとの区切り文字（`/` と `\\`）の違いを吸収し、パスの結合（`join`）・親ディレクトリ取得（`directory_name`）・拡張子取得（`extension`）を行う軽量ユーティリティです。特に `expand` 関数は `..` による親ディレクトリ脱出を検出して `Error(Nil)` を返すため、Web サーバーの静的ファイル配信時のディレクトリトラバーサル脆弱性対策に重宝します。",
			Features: []string{
				"Windows ドライブレター・バックスラッシュと POSIX スラッシュの両対応",
				"ディレクトリトラバーサル攻撃（../）を検出できる安全な filepath.expand",
				"外部 FFI 依存ゼロの純粋 Gleam 実装",
			},
			PrimaryImport: "import filepath",
			Modules: []HexModuleDoc{
				{
					Path:        "filepath",
					Description: "クロスプラットフォームなファイルパス分解・結合・検証。",
					Signatures: []string{
						"pub fn join(left: String, right: String) -> String",
						"pub fn extension(path: String) -> Result(String, Nil)",
						"pub fn base_name(path: String) -> String",
						"pub fn expand(path: String) -> Result(String, Nil)",
					},
				},
			},
			ExampleTitle: "安全なパス結合と拡張子チェック",
			ExampleCode: `import filepath
import gleam/io

pub fn main() {
  let full = filepath.join("src/components", "button.gleam")
  case filepath.extension(full) {
    Ok("gleam") -> io.println("Gleam module: " <> filepath.base_name(full))
    _ -> io.println("Other asset")
  }
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.1.0", Date: "2026-02", Changes: []string{"UNC パスおよび Windows ドライブプレフィックス処理の改善"}},
			},
		},
		{
			Name:          "tom",
			DisplayName:   "Tom TOML Parser",
			Version:       "1.1.1",
			Constraint:    ">= 1.0.0 and < 2.0.0",
			Publisher:     "lpil",
			Verified:      true,
			Downloads:     "390K",
			Rating:        "4.8",
			License:       "Apache-2.0",
			GleamVersion:  ">= 1.1.0",
			Repository:    "https://github.com/lpil/tom",
			HexURL:        "https://hex.pm/packages/tom",
			TargetSupport: "universal",
			TargetNotes:   "純粋な Gleam で実装された TOML v1.0 パーサーであり、BEAM・JavaScript 両モードで完全に動作します。",
			Category:      "Serialization / TOML",
			Tags:          []string{"toml", "config", "parser", "gleam.toml"},
			IconGlyph:     "📄",
			IconColor:     "#574f6d",
			Description:   "`gleam.toml` をはじめとする TOML v1.0 設定ファイルを純粋 Gleam で型安全にパースするライブラリ。",
			Overview: "Tom は外部 C/JS ライブラリに一切依存せず純粋な Gleam だけで実装された TOML v1.0 準拠パーサーです。`tom.parse` で構文木（`Dict(String, Toml)`）へ変換したあと、`tom.get_string` や `tom.get_table` にキーパス（`[\"javascript\", \"runtime\"]` など）を渡すだけでネストされた設定値を簡潔に取り出せます。",
			Features: []string{
				"TOML v1.0 仕様準拠（インラインテーブル、配列テーブル、日付時刻、複数行文字列）",
				"ネストしたキー配列 [\"section\", \"key\"] で値を直接取得する便利なゲッター群",
				"FFI ゼロのためブラウザ・エッジ・BEAM どこでも動作",
			},
			PrimaryImport: "import tom",
			Modules: []HexModuleDoc{
				{
					Path:        "tom",
					Description: "TOML 文字列のパースと階層キーによる型付き値抽出。",
					Signatures: []string{
						"pub fn parse(input: String) -> Result(Dict(String, Toml), ParseError)",
						"pub fn get_string(toml: Dict(String, Toml), key: List(String)) -> Result(String, GetError)",
						"pub fn get_bool(toml: Dict(String, Toml), key: List(String)) -> Result(Bool, GetError)",
					},
				},
			},
			ExampleTitle: "gleam.toml からターゲットとランタイム設定を読み取る例",
			ExampleCode: `import gleam/io
import gleam/result
import tom

pub fn read_runtime(raw_toml: String) -> Result(String, tom.GetError) {
  let assert Ok(parsed) = tom.parse(raw_toml)
  tom.get_string(parsed, ["javascript", "runtime"])
}

pub fn main() {
  let sample = "[javascript]\nruntime = \"nodejs\"\n"
  io.println("Runtime: " <> result.unwrap(read_runtime(sample), "default"))
}
`,
			PackageDeps: []string{"gleam_stdlib"},
			Changelog: []HexReleaseNote{
				{Version: "1.1.1", Date: "2026-04", Changes: []string{"長大な配列パース時の末尾再帰最適化"}},
			},
		},
		{
			Name:          "modem",
			DisplayName:   "Modem Client-Side Router",
			Version:       "2.0.1",
			Constraint:    ">= 2.0.0 and < 3.0.0",
			Publisher:     "lustre-labs",
			Verified:      true,
			Downloads:     "195K",
			Rating:        "4.9",
			License:       "MIT",
			GleamVersion:  ">= 1.4.0",
			Repository:    "https://github.com/lustre-labs/modem",
			HexURL:        "https://hex.pm/packages/modem",
			TargetSupport: "javascript",
			TargetNotes:   "JavaScript モード（ブラウザ History API）向けです。Lustre SPA と組み合わせてページリロードなしのクライアントルーティングを実現します。",
			Category:      "Frontend / ルーティング",
			Tags:          []string{"router", "spa", "lustre", "history-api", "navigation"},
			IconGlyph:     "🔀",
			IconColor:     "#6e4568",
			Description:   "Lustre SPA のための宣言的クライアントサイドルーター（ブラウザ History API・リンクインターセプト自動対応）。",
			Overview: "Modem は Lustre 製シングルページアプリケーション（SPA）に、標準的な `<a href=\"/users/42\">` タグのクリック自動インターセプト、ブラウザの戻る／進むボタン（`popstate`）購読、プログラマティックな URL 遷移を追加する公式コンパニオンパッケージです。特別な `<Link>` コンポーネントを強制せず、通常の HTML `<a>` タグがそのまま高速 SPA 遷移として機能します。",
			Features: []string{
				"通常の <a href=\"...\"> を自動検知してフルリロードなしの SPA 遷移に変換",
				"外部リンクや target=\"_blank\"、修飾キー付きクリックはブラウザ標準動作を自動維持",
				"gleam/uri の Uri 型と直結し、パスとクエリパラメータをパターンマッチで分岐可能",
			},
			PrimaryImport: "import modem",
			Modules: []HexModuleDoc{
				{
					Path:        "modem",
					Description: "Lustre Effect として動作するブラウザ URL ルーティング購読・遷移 API。",
					Signatures: []string{
						"pub fn init(on_url_change: fn(Uri) -> msg) -> Effect(msg)",
						"pub fn push(path: String, query: Option(String), fragment: Option(String)) -> Effect(msg)",
					},
				},
			},
			ExampleTitle: "URL 変更イベントを Lustre の Msg に接続するルーター構成",
			ExampleCode: `import gleam/option.{None}
import gleam/uri.{type Uri}
import lustre/effect.{type Effect}
import modem

pub type Route {
  Home
  Profile(username: String)
  NotFound
}

pub fn parse_route(uri: Uri) -> Route {
  case uri.path_segments(uri.path) {
    [] -> Home
    ["users", name] -> Profile(name)
    _ -> NotFound
  }
}

pub fn navigate_to_profile(name: String) -> Effect(msg) {
  modem.push("/users/" <> name, None, None)
}
`,
			PackageDeps: []string{"gleam_stdlib", "lustre"},
			Changelog: []HexReleaseNote{
				{Version: "2.0.1", Date: "2026-08", Changes: []string{"ハッシュフラグメント（#section）スクロール制御の強化"}},
			},
		},
	}
}
