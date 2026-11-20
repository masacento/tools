# Rust EPUB-to-XTC Rendering Plan

この計画は、現在の Python レンダラーを置き換える、または並走できる Rust 製 EPUB/TXT/Markdown -> XTC/XTCH レンダラーを設計するためのものです。最優先条件は以下です。

- 日本語縦書き、ルビ、縦中横、約物補正、ページ分割を重視する
- xteink 向けの固定画像レンダリングを目的にし、汎用ブラウザ互換レンダラーを目指さない
- libc / FreeType / HarfBuzz C library / Chromium / WebView 依存を避ける
- 可能な限り pure Rust crate で構成し、静的配布とクロスビルドを容易にする
- 既存 Python 実装の出力互換性をゴールデン画像で検証する

## 1. 方針

本命は **Rust + 自前縦書きレイアウト + pure Rust フォント/画像処理** とする。

Vivliostyle や SILE のような日本語組版 OSS は強力だが、今回の用途ではそのまま組み込まない。これらは挙動確認や仕様判断の参照実装として使う。XTC/XTCH では最終出力がページ画像なので、HTML/CSS 全互換よりも、EPUB から必要な文書構造だけを抽出して専用レイアウトへ流し込むほうが実装範囲を制御しやすい。

## 2. 参照候補

### 2.1 直接参考にする候補

- `mayocream/koharu/koharu-renderer`
  - URL: https://github.com/mayocream/koharu/tree/main/koharu-renderer
  - Rust の縦書き CJK レイアウト実装として調査対象。
  - swash / fontdb ベース、UAX #50、OpenType `vert` / `vrt2` への言及があり、今回の libc 回避方針と相性がよい可能性がある。
  - 採用判断前に確認すること:
    - ライセンス
    - `fontdb`, `swash` 以外の native dependency
    - 縦書き文字分類、禁則、約物、ルビ、縦中横の実装範囲
    - ラスタライズ結果を `image::GrayImage` へ落とせるか

- `mu_epub`
  - URL: https://docs.rs/mu_epub/
  - EPUB 解析、XHTML token stream、オプションの pagination を持つ。
  - 組み込み/低メモリ寄りの設計なので、EPUB 展開と spine/manifest 処理の参考にする。
  - そのまま採用する場合は API 安定性、ライセンス、HTML/CSS 対応範囲を確認する。

- `epub_parser`
  - URL: https://docs.rs/epub-parser/
  - EPUB container、OPF、NCX、画像抽出などの参考。
  - テキスト抽出寄りなので、レンダリング用 DOM 生成に使えるかは要検証。

- `xhtml_parser`
  - URL: https://lib.rs/crates/xhtml_parser
  - EPUB 向け XHTML tree parser の参考。
  - ライセンスが MIT and LGPL-3.0-or-later と表示されているため、直接採用は慎重に判断する。

### 2.2 挙動比較・仕様参照に使う候補

- Vivliostyle
  - URL: https://vivliostyle.org/
  - CSS 組版、日本語縦書き、ルビ、ページ分割の比較対象。
  - JS/ブラウザ系なので今回の Rust コアには組み込まない。

- SILE
  - URL: https://sile-typesetter.org/
  - 日本語縦組み `tate` package、`ruby` package、JLReq 準拠方針の参考。
  - Lua/native 依存が絡むため、直接採用はしない。

- W3C JLReq
  - URL: https://www.w3.org/TR/jlreq/
  - 日本語組版仕様の基準。
  - 禁則、約物、ルビ、行間、字間、縦中横、欧文混植の判断基準として参照する。

- Unicode UAX #50
  - URL: https://www.unicode.org/reports/tr50/
  - 縦書き時の文字方向分類の基準。
  - rotate / upright / transformed の初期分類テーブル生成に使う。

## 3. libc 依存を避けるためのライブラリ方針

### 3.1 優先候補

- ZIP/EPUB
  - `zip`
  - `quick-xml`
  - `roxmltree`

- HTML/XHTML
  - `html5ever`
  - `kuchiki`
  - 代替: EPUB XHTML が厳密なら `quick-xml` ベースの軽量 tree builder

- CSS
  - `cssparser`
  - `selectors`
  - 対応範囲は最小化する

- 画像
  - `image`
  - `tiny-skia`
  - `imageproc` は必要時のみ

- フォント/グリフ
  - `swash`
  - `fontdue`
  - `ttf-parser`
  - `rustybuzz` は shaping が必要な箇所のみ検討

- キャッシュ/並列
  - `lru` または `moka`
  - `rayon`

- CLI/設定
  - `clap`
  - `serde`
  - `toml`

### 3.2 原則避けるもの

- `freetype-rs`
- `harfbuzz_rs` など C HarfBuzz binding
- `pango`, `cairo`, `fontconfig` binding
- Chromium / WebView / headless browser
- OS フォント列挙に強く依存する設計

理由は、配布バイナリの native dependency、クロスビルド、Windows/macOS/Linux 差分、静的リンクの難しさが増えるため。

## 4. モジュール構成

```text
xtc-renderer/
  Cargo.toml
  crates/
    xtc_cli/
      src/main.rs
    xtc_core/
      src/lib.rs
      src/config.rs
      src/error.rs
    xtc_epub/
      src/container.rs
      src/opf.rs
      src/spine.rs
      src/resources.rs
    xtc_document/
      src/dom.rs
      src/html.rs
      src/css.rs
      src/normalize.rs
    xtc_jlayout/
      src/classify.rs
      src/line_break.rs
      src/kinsoku.rs
      src/tatechuyoko.rs
      src/ruby.rs
      src/composer.rs
      src/page.rs
    xtc_raster/
      src/font.rs
      src/glyph.rs
      src/cache.rs
      src/canvas.rs
      src/dither.rs
    xtc_container/
      src/xtc.rs
      src/xtch.rs
```

初期は workspace を分けすぎず、`xtc_core`, `xtc_epub`, `xtc_render`, `xtc_cli` 程度で始めてもよい。ただし責務境界は上記の通りに保つ。

## 5. データモデル

### 5.1 入力後の文書モデル

```rust
pub struct Book {
    pub metadata: Metadata,
    pub chapters: Vec<Chapter>,
    pub resources: ResourceStore,
}

pub struct Chapter {
    pub id: String,
    pub href: String,
    pub blocks: Vec<Block>,
}

pub enum Block {
    Paragraph(Vec<Inline>),
    Heading { level: u8, content: Vec<Inline> },
    Image(ImageRef),
    Break(PageBreak),
}

pub enum Inline {
    Text(TextRun),
    Ruby { base: Vec<Inline>, text: String },
    TateChuYoko(String),
    Image(ImageRef),
    Break,
}

pub struct TextRun {
    pub text: String,
    pub style: TextStyle,
}
```

### 5.2 レイアウト結果

```rust
pub struct PagePlan {
    pub index: usize,
    pub size: Size,
    pub glyphs: Vec<PlacedGlyph>,
    pub images: Vec<PlacedImage>,
    pub delayed_ruby: Vec<RubyOverlay>,
}

pub struct PlacedGlyph {
    pub glyph_key: GlyphKey,
    pub x: i32,
    pub y: i32,
    pub cell: Rect,
    pub paint: PaintMode,
}
```

ページ計画とラスタライズを分ける。これにより、禁則やルビのバグを画像差分だけでなく座標 JSON でも検証できる。

## 6. レンダリングパイプライン

```text
EPUB/TXT/Markdown
  -> InputReader
  -> Book/Chapter/Block/Inline
  -> StyleResolver
  -> VerticalComposer
  -> PagePlan[]
  -> Rasterizer
  -> GrayImage[]
  -> Threshold/Dither
  -> XTC/XTCH
```

### 6.1 EPUB 解析

- `META-INF/container.xml` から OPF を特定
- OPF manifest/spine を読む
- `nav.xhtml` / NCX は目次メタデータとして扱う
- spine 順に XHTML を処理
- 画像は `ResourceStore` に bytes と media type で保持
- 相対パス解決は OPF/XHTML の base path を保持して行う

### 6.2 HTML/CSS 正規化

初期対応タグ:

- `body`, `section`, `div`
- `p`, `br`, `hr`
- `h1` - `h6`
- `ruby`, `rb`, `rt`, `rp`
- `img`, `svg` は raster image のみ初期対応
- `strong`, `b`
- `em`, `i`
- `code`, `pre`
- `span`

初期 CSS 対応:

- `font-weight`
- `font-style`
- `font-size`
- `line-height`
- `text-align`
- `writing-mode`
- `page-break-before`, `break-before`
- `page-break-after`, `break-after`
- `display: none`

CSS は完全 cascade を目指さず、EPUB で実際に必要な範囲に限定する。

## 7. 日本語縦書き機能

### 7.1 文字方向分類

UAX #50 を基準に以下へ分類する。

- `Upright`: 漢字、かな、全角記号など
- `Rotate90`: 欧文、半角記号など
- `TateChuYokoCandidate`: 2-4 桁程度の数字、短い英数字
- `SpecialPunctuation`: 句読点、括弧、波ダッシュ、長音など

実装では UAX #50 テーブルを生成コードで取り込み、プロジェクト内に固定テーブルとして持つ。ランタイムで外部データを要求しない。

### 7.2 禁則処理

初期対応:

- 行頭禁則: 句読点、閉じ括弧、終わり約物、小書きかな等
- 行末禁則: 開き括弧、始め約物等
- 分離禁止: `...`, `!?`, 数字列、ルビ base と ruby
- ぶら下げは初期では未対応。必要なら句読点だけ後続フェーズで検討。

### 7.3 ルビ

- 本文 base を先に配置
- base のページ/列/座標を記録
- `RubyOverlay` としてページ確定時に描画
- ページまたぎ、列またぎの base は分割 ruby group として扱う
- 初期は mono-ruby 相当、次に group-ruby の均等配置へ拡張する

### 7.4 縦中横

初期ルール:

- 2 桁数字は自動で縦中横
- 3-4 桁数字は設定で許可
- 明示マークアップがある場合はそれを優先
- ASCII 英字は短い連続だけ候補にする

描画は横組みグリフ束を一つの glyph image として生成し、本文セル中央に配置する。

### 7.5 約物補正

既存 Python 実装のゴールデン画像を基準にする。

- 句読点
- 開き/閉じ括弧
- 中点
- 長音
- 波ダッシュ/チルダ類
- 小書きかな
- 漢数字「一」のような細い字形

補正値はフォント非依存の初期値を持ち、必要ならフォント別 override を持てる形にする。

## 8. フォント/ラスタライズ

### 8.1 方針

フォントはアプリ同梱の Noto Sans/Serif JP を明示ロードする。OS フォント探索は後回しにする。これにより、libc/fontconfig 依存と環境差分を避ける。

### 8.2 グリフキャッシュ

```rust
pub struct GlyphKey {
    pub font_id: FontId,
    pub font_size: u16,
    pub text: SmallString,
    pub bold: bool,
    pub italic: bool,
    pub rotate: Rotation,
    pub canvas_size: Option<u16>,
    pub position_mode: GlyphPositionMode,
}
```

キャッシュ対象:

- 単一文字 glyph image
- 縦中横 bundle
- ruby glyph
- 回転済み/斜体変換済み image

### 8.3 太字/斜体

- 太字は stroke ではなく、初期は同梱 bold font を使う
- fallback として stroke-like dilation を検討
- 斜体は affine shear で既存 Python と同等にする

## 9. XTC/XTCH 出力

既存 `tategakiXTC_gui_core_xtc.py` を仕様ソースとする。

- 画像サイズ
- ページ順
- メタデータ
- 2値化閾値
- ディザリング
- XTCH 高コントラスト変換

最初は Python 出力と byte 完全一致を目指さず、端末表示互換と画像差分許容値で検証する。コンテナ仕様が安定したら byte-level regression を追加する。

## 10. 検証計画

### 10.1 既存資産を使う

既存の `tests/golden_images/` を Rust 実装の最初の比較対象にする。

優先ゴールデン:

- `glyph_ichi.png`
- `glyph_chouon.png`
- `glyph_small_kana_ya.png`
- `tatechuyoko_2025.png`
- `page_consecutive_punctuation.png`
- `page_closing_bracket_period.png`
- `ruby_across_columns_layout.png`
- `ruby_across_pages_layout.png`
- `page_x3_profile_layout.png`
- `page_x4_profile_layout.png`

### 10.2 テスト種別

- unit test
  - 文字分類
  - 禁則
  - 縦中横判定
  - ruby group split
  - EPUB path resolution

- snapshot test
  - `PagePlan` JSON
  - glyph bbox
  - ruby overlay coordinates

- image regression
  - perceptual hash
  - pixel diff threshold
  - binary output diff

- fixture EPUB
  - ruby
  - image
  - CSS bold/italic
  - chapter break
  - nested span
  - malformed but common EPUB XHTML

## 11. 実装フェーズ

### Phase 0: 調査

- `koharu-renderer` の依存、ライセンス、縦書き処理を読む
- `swash`, `fontdue`, `rustybuzz` の libc 依存有無を `cargo tree` で確認
- `mu_epub`, `epub_parser` の API と依存を確認
- 既存 Python の XTC/XTCH コンテナ仕様を抽出する

完了条件:

- 採用 crate 候補表ができている
- native dependency を含む crate が一覧化されている
- MVP の crate set が決まっている

### Phase 1: Rust workspace と CLI skeleton

- `xtc-renderer` workspace を追加
- `xtc-render --input book.epub --output out.xtc --profile x4` を用意
- 設定構造体を Python `ConversionArgs` 相当にする
- まだレンダリングせず、入力情報とページ設定を JSON 出力できるようにする

完了条件:

- `cargo test`
- `cargo run -- inspect sample.epub`

### Phase 2: EPUB -> 文書モデル

- EPUB container/OPF/spine/manifest を読む
- spine 順に XHTML を chapter に変換
- `ruby`, `img`, `p`, `br`, `strong`, `em` を内部モデルへ落とす
- 画像 resource を取り出す

完了条件:

- fixture EPUB から `Book` JSON を生成
- ruby base/text が失われない
- 画像 href が解決できる

### Phase 3: 縦書き PagePlan

- `VerticalComposer` 実装
- 右上開始、上から下、右から左のページ分割
- 禁則の最小実装
- ルビ overlay plan
- 縦中横 plan

完了条件:

- テキストだけのページ座標が生成される
- ruby across columns/pages の plan test が通る
- 画像なしで page count が安定する

### Phase 4: グリフ raster

- 同梱 Noto JP font をロード
- 単一 glyph を grayscale image に描画
- trim-to-ink
- rotate/shear
- glyph cache
- 句読点/括弧/波ダッシュ補正

完了条件:

- `glyph_ichi.png`, `glyph_chouon.png`, `glyph_small_kana_ya.png` に近い出力
- cache hit/miss metrics が取れる

### Phase 5: ページ raster

- `PagePlan` から `GrayImage` を生成
- ruby overlay を最後に描画
- 画像埋め込みと縮小
- threshold/dither

完了条件:

- `page_x3_profile_layout.png`, `page_x4_profile_layout.png` との画像差分が許容範囲
- ruby/tatechuyoko のゴールデンが通る

### Phase 6: XTC/XTCH writer

- XTC container writer
- XTCH variant
- メタデータ
- Python 版 reader で読めることを確認

完了条件:

- Rust 生成 XTC/XTCH を既存 GUI/ビューアで開ける
- 端末表示でページ順、濃度、サイズが正しい

### Phase 7: 統合と移行

- Python GUI から Rust CLI を呼び出せる adapter を追加
- preview 用に `--max-pages` と base64/PNG 出力を用意
- progress JSON lines を出す
- cancellation は process kill または stdin command で対応

完了条件:

- GUI から EPUB preview が動く
- GUI から XTC/XTCH 変換が動く
- 失敗時のエラーが Python 側に表示できる

## 12. リスク

- pure Rust フォント処理で日本語縦書き OpenType 機能の再現性が不足する可能性
- Vivliostyle/SILE と同等の CSS 組版を目指すと範囲が膨らむ
- EPUB は実データの揺れが大きく、XHTML/XML parser の厳密さだけでは足りない可能性
- Python Pillow と Rust rasterizer の glyph bbox が完全一致しない可能性
- ルビのページまたぎは座標計画と描画順序を分けないと破綻しやすい

## 13. 判断基準

Rust 実装を進める価値があるかは、Phase 4 までで判断する。

- libc なしで同梱 Noto JP を安定描画できる
- 句読点/括弧/長音/波ダッシュの補正が許容品質に達する
- ルビと縦中横の page plan が既存 Python と大きくズレない
- 画像差分テストで主要 golden が近い
- Windows/macOS/Linux で native dependency なしに build できる

ここを満たせない場合は、Rust コアは EPUB/レイアウトまでに限定し、ラスタライズだけ別案を検討する。ただし C HarfBuzz/FreeType 依存へ戻す判断は、配布要件とトレードオフを明示してから行う。
