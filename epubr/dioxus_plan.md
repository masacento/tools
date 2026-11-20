# Dioxus 版 EPUB リーダー刷新計画 (dioxus-desktop)

## 目的

現行の blitz + winit ベースのネイティブ実装を、**Dioxus** (https://github.com/DioxusLabs/dioxus) の **`dioxus-desktop`** ターゲットへ刷新する。

`dioxus-desktop` は OS 標準の WebView (macOS は WKWebView, Windows は WebView2, Linux は WebKitGTK) を `wry` 経由で埋め込み、その中で Dioxus が DOM を操作する構成。要するに **「Rust が直接 HTML/CSS を描く Web ブラウザを内蔵したネイティブアプリ」** になる。

- ブラウザのネイティブ HTML/CSS エンジンで EPUB を直接描画 → blitz pre-alpha のレイアウト不具合・フォント問題から解放
- ブラウザの CSS Multi-column を使った本物のページング → 自前の `paginate_html` ヒューリスティックを破棄
- ファイルダイアログ・TOC・進捗 UI を Dioxus のコンポーネントとして提供
- WASM ではないのでデバッグ・配布・OS 連携 (ファイルダイアログ等) がシンプル
- `std::fs` / `rbook` / `tokio` がそのまま使える

## 現状の整理

| 項目 | 現状 (blitz 版) | 課題 |
|------|----------------|------|
| レンダラ | blitz 0.3 alpha + Vello | pre-alpha でレイアウトバグ・フォント未対応 |
| ウィンドウ | winit + blitz-shell | 自前 winit ハンドラが冗長 |
| EPUB 解析 | `rbook` で `std::fs` 経由展開 | dioxus-desktop でも継続利用可 |
| 資源参照 | tempdir + `file://` 絶対 URL | wry のカスタムプロトコルへ置換するとさらにクリーン |
| ページ送り | バイト数ヒューリスティックで block 分割 (`app.rs:275-323`) | 画像・縦書き・複雑な CSS で破綻しがち |
| キー操作 | `←/→/Space/S` を winit で受信 | WebView 内の `keydown` で代替可能 |
| UI 補助 | なし | Dioxus でツールバー/TOC/プログレスを足せる |

## 技術選定

### Dioxus レンダラ

| レンダラ | 採用 | 理由 |
|---------|------|------|
| `dioxus-desktop` (WebView/wry) | ✅ 本命 | 今回の要件。OS の WebView を活用、std/rbook/tokio が使える |
| `dioxus-web` (WASM) | △ 副選択肢 | 同コードでブラウザ向けにも出せる余地。SW/VFS が必要で別途設計 |
| `dioxus-native` (Blitz バックエンド) | ❌ | 結局 blitz に戻る |

**結論**: `dioxus-desktop` を主ターゲットに、コア層 (`epub::EpubBook`, `vfs`) は WASM でも動くよう `std::fs` を直接使わず抽象化しておく。将来 `dioxus-web` を足すときに最小差分で済むようにする。

### 依存クレート (新 Cargo.toml の方針)

| 用途 | クレート | 備考 |
|------|---------|------|
| UI フレームワーク | `dioxus` (with `desktop` feature) | components / signals / hooks / `dioxus-document` |
| ビルドツール | `dioxus-cli` (`dx serve`, `dx bundle`) | dev hot-reload, ネイティブバンドル |
| WebView 制御 | `dioxus-desktop` (内部で `wry` / `tao`) | カスタムプロトコル登録、メニュー、ファイルダイアログ |
| EPUB 展開 | `rbook` 0.7 | 既存。継続利用 |
| 一時資源 | (任意) `tempfile` | カスタムプロトコルにする場合は不要、file:// にする場合は継続 |
| ファイルダイアログ | `rfd` 0.15 | OS ネイティブ open dialog |
| URL 操作 | `url` | 既存 |
| ロギング | `tracing` + `tracing-subscriber` | OS コンソール出力 |
| エラー | `anyhow` | 既存 |

撤去するもの: `blitz*`, `blitz-shell`, `blitz-html`, `blitz-dom`, `anyrender_vello`, `winit` (dioxus-desktop 内部の `tao` が代替)。`tokio` は dioxus-desktop が抱える分で十分。

### 既存資産の扱い

| 既存 | 新版での扱い |
|------|--------------|
| `src/epub.rs` の `EpubExtractor` | **大半を流用**。tempdir 展開と spine path 取得はそのまま、`spine_url` は file:// でなく `epub://` に変える（後述）。テストは継続 |
| `src/main.rs` (winit + blitz-shell の起動) | **撤去**。`dioxus::launch` ベースに書き換え |
| `src/app.rs` (winit ApplicationHandler) | **撤去**。Dioxus の `Reader` コンポーネントが置き換え |
| `paginate_html` / `replace_svg_image_with_img` / `inject_reader_style` | **削除**。ブラウザ標準の CSS columns + WebView の SVG 描画で代替 |

## アーキテクチャ

### 全体像

```
┌─────────────────────────────────────────────────────────┐
│ Native window (tao + wry, dioxus-desktop が起動)         │
│                                                         │
│  ┌────────────── WebView (WKWebView 等) ──────────────┐ │
│  │                                                    │ │
│  │  ┌─────────────┐    ┌─────────────────────────┐    │ │
│  │  │ Dioxus shell│    │ <iframe> (本文)         │    │ │
│  │  │  - Toolbar  │    │  - 現在のspine          │    │ │
│  │  │  - TOC      │    │  - CSS columns          │    │ │
│  │  │  - Progress │    │  - 横スクロール = 頁    │    │ │
│  │  └──────┬──────┘    └──────────┬──────────────┘    │ │
│  │         │ select spine          │ epub:// resource │ │
│  └─────────┼────────────────────────┼─────────────────┘ │
│            ▼                        ▼                   │
│  ┌─────────────────────────────────────────────────┐    │
│  │ Rust 側 (use_signal で共有)                     │    │
│  │  - EpubBook (rbook ラッパ + tempdir or VFS)     │    │
│  │  - ReaderState (spine idx, page idx, total)     │    │
│  └─────────────────────────────────────────────────┘    │
│                       ▲                                 │
│  ┌────────────────────┴─────────────────────────────┐   │
│  │ wry custom protocol handler:                     │   │
│  │   epub://book/<spine_or_asset_path>              │   │
│  │   → tempdir/VFS から bytes を返す + Content-Type │   │
│  └──────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────┘
```

### 資源配信の選択肢

WebView 内の XHTML には `<link href="../styles/style.css">` のような相対参照が多い。dioxus-desktop でこれを解決するには 2 案:

| 案 | 概要 | 採用可否 |
|----|------|---------|
| **A. wry カスタムプロトコル `epub://`** | `WebViewBuilder::with_custom_protocol("epub", ...)` で fetch を捕捉し、tempdir/VFS から返す。iframe.src は `epub://book/<href>` | ✅ 採用 (本命) |
| **B. tempdir + file:// (現行と同じ)** | wry でも file:// アクセスは可能 (`with_browser_accessible_folder` 等)。最小変更で済む | △ フォールバック。CORS / 同一オリジン制約に注意 |

#### A 採用の理由

- ファイルシステムに書き出さないので速い + ライフサイクルが綺麗
- `epub://` を 1 オリジンとして扱えるので CORS や `localStorage` の挙動も予測可能
- パスから直接 VFS を引けるのでセキュリティ境界が明示的
- 将来 `dioxus-web` 移植時に Service Worker の責務とほぼ同じ抽象になる

ただし wry のカスタムプロトコルは macOS の WKWebView でフラグや初期化順の罠がある (有名な「`http(s)`/`https` 以外はクロスオリジン扱い」問題)。**MVP では B (file://) を使い、Phase 5 で A に移行**、というふうに段階分けしてもよい。

### ページング (CSS columns)

iframe 内に追加注入するスタイル。

```css
html { overflow: hidden; height: 100vh; }
body {
  column-width: 100vw;
  column-gap: 0;
  height: 100vh;
  margin: 0;
  padding: clamp(24px, 5vh, 48px) clamp(20px, 6vw, 64px);
  break-inside: avoid;
  -webkit-column-break-inside: avoid;
}
img, svg, video, table, pre { max-width: 100%; break-inside: avoid; }
```

- WebView が本文を「画面幅 = 1 列」で自動分割
- ページ送り = `iframe.contentWindow.scrollTo({ left: page * width })`
- 総ページ数 = `scrollWidth / clientWidth` (load + ResizeObserver で再計算)
- 縦書き (`writing-mode: vertical-rl`) は逆方向スクロールに切替

これで現行 `paginate_html` の手書きヒューリスティック (ブロック分割 + バイト数ウェイト) は不要になる。

### コンポーネント構成 (Dioxus)

```rust
// 擬似コード
fn App() -> Element {
    let book = use_signal(|| Option::<Arc<EpubBook>>::None);

    rsx! {
        document::Stylesheet { href: asset!("/assets/index.css") }
        div { class: "app",
            Toolbar { book }
            div { class: "main",
                if let Some(b) = book.read().as_ref() {
                    TocSidebar { book: b.clone() }
                    Reader { book: b.clone() }
                } else {
                    Welcome { on_open: move |b| book.set(Some(b)) }
                }
            }
        }
    }
}
```

| コンポーネント | 責務 |
|---------------|------|
| `Welcome` | 初期画面。「ファイルを開く」ボタン → `rfd::AsyncFileDialog`、ドロップ受付。CLI 引数があれば自動オープン |
| `Toolbar` | タイトル・著者表示、ページ送りボタン、TOC トグル、進捗 (`spine i/N · page p/P`) |
| `TocSidebar` | TOC をツリーで表示。クリックで `current_spine` 更新 + 必要なら fragment ジャンプ |
| `Reader` | iframe 1 個。`current_spine` 変化で `iframe.src` 更新。load 後に CSS inject + ページ計測。`keydown` でページ送り |

### 状態モデル

```rust
struct EpubBook {
    id: String,                       // ランダム UUID。プロトコル URL のスコープ
    metadata: Metadata,               // title, creator, language
    spine: Vec<SpineItem>,            // { href: String, manifest_id: String }
    toc: Vec<TocEntry>,               // ネスト可能
    source: BookSource,               // A: VFS (HashMap<path, Bytes>) / B: TempDir
}

struct ReaderState {
    current_spine: usize,
    current_page: usize,              // iframe 内の左スクロール位置由来
    pages_in_current_spine: usize,    // resize 時に再計算
}
```

`book` は `Signal<Option<Arc<EpubBook>>>`、`reader_state` は `Signal<ReaderState>` として `use_context_provider` で配下に共有する。

### 起動フロー

```
1. main()
   - tracing 初期化
   - dioxus::LaunchBuilder::desktop()
       .with_cfg(Config::new()
           .with_window(WindowBuilder::new().with_title("epubr").with_inner_size(...))
           .with_custom_protocol("epub", handle_epub_protocol))  // 案 A の場合
       .launch(App)

2. App マウント
   - CLI 引数 (env::args) があれば EpubBook::open(path) → book シグナル更新
   - なければ Welcome 表示

3. ファイル選択 (rfd) または CLI
   - tokio::task::spawn_blocking で rbook 解析 (重い場合)
   - tempdir or VFS 構築
   - book シグナル更新

4. Reader が iframe.src = "epub://<id>/<spine[0].href>" にする

5. iframe load
   - <head> へ columns CSS をインジェクト (eval_in_iframe / postMessage)
   - 親で keydown を捕まえ、ページ計算 + scrollTo

6. ページ送り
   - 同 spine 内: scrollTo(page * width)
   - 末尾を超えたら current_spine += 1, src 更新, page = 0
```

## 実装ステップ

### Phase 0: プロジェクト整備

1. `Cargo.toml` 書き換え
   - 削除: `blitz*`, `blitz-shell`, `blitz-html`, `blitz-dom`, `anyrender_vello`, `winit`, `image`
   - 追加: `dioxus` (features=["desktop"]), `rfd`, `tracing`, `tracing-subscriber`
   - 維持: `rbook`, `tempfile`, `url`, `anyhow`, `tokio`
2. `dioxus-cli` を `cargo install dioxus-cli --locked` (or `cargo binstall`)
3. `Dioxus.toml` 追加 (desktop app 設定、bundle メタ)
4. `assets/index.css` を新規作成 (アプリ全体の最低限のスタイル)

### Phase 1: 起動雛形

1. `src/main.rs` を Dioxus エントリへ全置換
2. `App` コンポーネントだけで「Hello epubr」が出ることを確認 (`dx serve`)
3. `Config::with_window` でタイトルとサイズ
4. CLI 引数を受ける枠だけ用意 (まだ何もしない)

### Phase 2: EPUB コア層 + Welcome

1. `src/epub/mod.rs`: `EpubBook::open(path)`, `EpubBook::from_bytes(bytes)`
   - 内部で rbook 呼び出し
   - tempdir 展開 (MVP は file:// 案 B)
   - メタデータ・spine・TOC 取得
2. 既存テスト (`extracts_manifest_resources_under_container_paths`, `preserves_nested_spine_document_location_for_relative_assets`) を新 API に合わせて移植
3. `Welcome` コンポーネント: `<button>` で `rfd::AsyncFileDialog` を起動 → `EpubBook::open` → `book` シグナル更新

### Phase 3: Reader (iframe + ページング)

1. `Reader` コンポーネント: iframe 要素を rsx で出す
2. `use_effect`: `book` / `current_spine` 変化で `iframe.src` を更新
3. iframe `onload` で:
   - WebView の `eval` から CSS columns inject
   - `pages_in_current_spine` を計算して reader_state に書き戻し
4. ルートで `onkeydown` (`←/→/Space/PageUp/PageDown`) を受け、ページ送り
5. リサイズ → ResizeObserver → 再計測

### Phase 4: Toolbar + TOC

1. `Toolbar`: タイトル・著者・進捗・ボタン
2. `TocSidebar`: rbook の TOC をツリー描画。クリックで spine 切替
3. ヘッダから「ファイルを開く」「閉じる」も呼べるように

### Phase 5: 資源配信を `epub://` プロトコルに切替 (任意)

1. `with_custom_protocol("epub", handler)` を Config に追加
2. handler は `Arc<EpubBook>` を共有メモリで参照し、URL のパスを VFS で引いて `Response<Vec<u8>>` を返す
3. tempdir 展開を撤去 (案 B → 案 A 完全移行)
4. テストを VFS ベースに書き換え

### Phase 6: 仕上げ

1. ロード進捗 / エラー UI / ショートカット表示
2. メニューバー (`tao::menu` 経由で File → Open, View → Toggle TOC)
3. しおり (`localStorage` 相当として WebView の `localStorage` か OS 設定ディレクトリへ JSON 永続化)
4. `dx bundle --platform desktop` で macOS `.dmg` / Windows `.msi` / Linux AppImage を出す
5. README にビルド手順 + ショートカット表

## 機能リスト (MVP)

- [ ] **ファイルオープン**: CLI 引数 / ファイルダイアログ / ドラッグ&ドロップ
- [ ] **メタデータ表示**: タイトル・著者・進捗をツールバーに
- [ ] **ページめくり**: `←/→/Space/PageUp/PageDown` + ボタン
- [ ] **HTML/CSS 表示**: WebView ネイティブ描画
- [ ] **画像表示**: file:// (Phase 0–4) → epub:// (Phase 5)
- [ ] **TOC**: サイドバーから章ジャンプ (フラグメント対応)
- [ ] **CSS columns ページング**: リサイズ追従

## 任意 (拡張)

- [ ] フォントサイズ・行間スライダ → iframe にカスタムプロパティ inject
- [ ] ダーク/ライトテーマ (`prefers-color-scheme` 連動)
- [ ] 進捗の永続化 (book ハッシュ → spine/page)
- [ ] しおり / 全文検索 (VFS 内 XHTML を grep)
- [ ] `dioxus-web` ターゲット追加 (Service Worker 経由配信、別計画)

## 懸念事項・対策

| 懸念 | 対策 |
|------|------|
| カスタムプロトコル `epub://` のクロスオリジン扱い (特に macOS WKWebView) | Phase 5 で確認。最悪 `https://epubr.localhost/...` 形式の独自スキームに切替 (wry が対応) |
| WebView バージョン差異 (Linux WebKitGTK は古めで CSS columns に微差) | columns 周りは `@supports` で fallback、Linux でのみ縦スクロールにする |
| 縦書き本 (`writing-mode: vertical-rl`) の columns 挙動 | `writing-mode` を検出してスクロール方向を反転、または `column-height` 系プロパティを試す |
| 巨大 EPUB の解凍がメインスレッドを止める | `tokio::task::spawn_blocking` で rbook 展開を別スレッドへ |
| iframe `onload` 後に CSS inject すると一瞬チラつく | `srcdoc` で組み立て直すか、初回レンダ前に `document.write` 相当を使う |
| spine 単位より細かい遷移 (`#fragment`) | `iframe.contentDocument.getElementById(frag)?.scrollIntoView()` を `onload` 後 + columns 計算後に呼ぶ |
| dioxus-cli のバージョンと dioxus crate のバージョン整合 | `Cargo.toml` と `dx` を同一マイナーに固定、CI で `dx --version` をチェック |

## 互換性に関する判断

- **CLI 引数で開く既存 UX は維持**: `epubr book.epub` も継続サポート (Welcome をスキップ)
- **スクリーンショット (`KeyS`) 機能は廃止**: OS 標準で代替
- **既存テスト**: `EpubBook::open` の API に合わせて書き換え、`ai.epub` / `news.epub` のフィクスチャは継続利用

## 推奨タイムライン

| 週 | 内容 |
|----|------|
| 1 | Phase 0–1 (依存入替 + Hello epubr が出る) |
| 2 | Phase 2 (EPUB コア層 + Welcome から開ける) |
| 3 | Phase 3 (Reader iframe + ページング) |
| 4 | Phase 4 (Toolbar + TOC) |
| 5 | Phase 5–6 (`epub://` 移行 + バンドル + 仕上げ) |

## 最初のコミットで触るファイル

- `Cargo.toml` — 依存総入れ替え
- `Dioxus.toml` — 新規 (desktop bundle メタ)
- `assets/index.css` — 新規
- `src/main.rs` — Dioxus エントリへ書き換え
- `src/components/mod.rs` — 新規 (welcome/toolbar/toc/reader)
- `src/components/{welcome,toolbar,toc,reader}.rs` — 新規
- `src/epub/mod.rs` — 新パーサ (現行 `src/epub.rs` から移行)
- `src/protocol.rs` — 新規 (Phase 5 で実装、空ファイルでも可)
- `src/app.rs` — 削除
- `src/epub.rs` — `src/epub/mod.rs` に置換のため削除

## 採用判断の要点 (TL;DR)

- WebView ネイティブで EPUB を描く → blitz/winit を捨て **`dioxus-desktop`** へ
- 資源配信は MVP で **tempdir + file://** をそのまま流用 → 安定後に **`epub://` カスタムプロトコル**へ移行
- ページングはブラウザの **CSS multi-column + 横スクロール** に任せ、自前ヒューリスティックを廃止
- EPUB 解析は **`rbook` を継続利用** (WASM ではないので問題なし)
- Dioxus シェルで **Welcome / Toolbar / TocSidebar / Reader** に分離し、ファイルダイアログは `rfd`
- 配布は `dx bundle --platform desktop` で OS ごとのインストーラを生成
