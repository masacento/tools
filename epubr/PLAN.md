# blitz EPUB Reader 実装計画

## 目標
シンプルな EPUB プレビューアプリ。blitz 単体で、EPUB を一時ディレクトリに展開し file:// プロトコル経由で表示する。**表示以外の機能は不要**。

## 技術選定

| 用途 | Crate | 理由 |
|------|-------|------|
| HTML/CSS レンダリング | `blitz` | HTML/CSS を GPU でレンダリング。WebView 不要 |
| EPUB 読み込み | `rbook` | EPUB2/3 対応、高レベル API、ファイル抽出に最適 |
| 一時ディレクトリ | `tempfile` | EPUB 内容の展開先。OS 標準のテンポラリ領域 |
| URL 処理 | `url` | file:// プロトコル構築用（blitz 依存に含まれる可能性あり） |

## なぜこの方式か

- **独自 NetProvider は不要**: EPUB 内の画像/CSS を `file://` で参照させるため、blitz の標準 `blitz-net::Provider` で十分
- **XHTML は変換しない**: `blitz-html` が `xml5ever` で XHTML をネイティブパースするため、そのまま渡せる
- **軽量**: WebView やブラウザエンジンを内包せず、blitz のみで完結

## アーキテクチャ

### データフロー
```
EPUB ファイルパス
  → rbook::Epub::new() で読み込み
    → 一時ディレクトリに画像/CSS/XHTML を展開
      → spine から現在の章の XHTML パスを特定
        → file:// プロトコルで blitz に読ませる
          → blitz-shell のウィンドウで表示
            → キーボードイベント（←→）で spine 移動
              → 次/前の XHTML を差し替え
```

### 主要モジュール

| モジュール | 責務 |
|-----------|------|
| `main.rs` | アプリ起動、EPUB 読み込み、一時ディレクトリ初期化、blitz 起動 |
| `epub.rs` | `EpubExtractor` — rbook で EPUB を読み込み、一時ディレクトリへ展開。spine/メタデータ管理 |
| `app.rs` | `EpubApp` — blitz-shell の ApplicationHandler。キーボードイベントでページ切替 |

### 一時ディレクトリ構造
```
/tmp/epubr-XXXXXX/
├── OEBPS/
│   ├── Text/
│   │   └── chapter1.xhtml
│   ├── Images/
│   │   └── cover.jpg
│   └── Styles/
│       └── style.css
└── META-INF/
    └── container.xml
```

`base_url = file:///tmp/epubr-XXXXXX/OEBPS/` を設定し、XHTML 内の相対パスが解決されるようにする。

## 実装ステップ

1. **依存追加** — Cargo.toml に `blitz`, `rbook`, `tempfile` を追加
2. **EPUB 展開** — rbook で EPUB を開き、manifest の全リソースを一時ディレクトリに書き出し
3. **最初のページ表示** — spine[0] の XHTML を `HtmlDocument::from_html()` で読み込み、blitz ウィンドウ表示
4. **ページ切替** — `←` / `→` キーで spine インデックスを移動し、`replace_document()` で差し替え
5. **メタデータ表示** — ウィンドウタイトルにタイトル・作者を表示

## 機能リスト（MVP）

- [ ] **ファイルオープン**: コマンドライン引数で EPUB を開く
- [ ] **メタデータ表示**: ウィンドウタイトルにタイトルを表示
- [ ] **ページめくり**: `←` / `→` キーで spine 単位移動
- [ ] **HTML/CSS 表示**: blitz/Stylo で EPUB の XHTML+CSS をそのままレンダリング
- [ ] **画像表示**: 一時ディレクトリ内の画像を file:// で自動解決
- [ ] **スクロール**: blitz-shell 標準のスクロール機能

## 懸念事項・回避策

| 懸念 | 回避策 |
|------|--------|
| blitz pre-alpha（バグあり） | シンプルな EPUB（基本 HTML/CSS のみ）を対象とする |
| インタラクティブ性不足（ボタン等） | キーボードショートカットで代替。マウスクリックは不要 |
| フォント埋め込み EPUB | blitz/Parley のフォント処理に依存。未対応の場合はシステムフォントで代替表示 |
| 大容量 EPUB | 一時ディレクトリへの展開時間が長くなる可能性。非同期展開を検討 |

## 拡張時の候補（非必須）

- `dioxus-native` 移行: ボタン UI やファイルダイアログが必要になった場合
- TOC 表示: `rbook::Epub::toc()` で目次を抽出し、サイドバー表示
