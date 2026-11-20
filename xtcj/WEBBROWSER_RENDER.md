# Chrome Headless EPUB-to-XTC Rendering Plan

この計画は、pure Rust 自前組版ではなく **Chrome headless / Chromium rendering engine** を前提に、EPUB/TXT/Markdown を xteink 向け固定画像、最終的には XTC/XTCH へ変換するための再設計である。

`PLAN.md` の pure Rust 方針は配布性に優れる一方、日本語縦書き、ルビ、縦中横、約物、禁則、CSS cascade を短期間で再現するには範囲が大きすぎる。実際に自前 glyph 配置を試した結果、`ー`、小書きかな、句読点、括弧などで品質問題が出た。したがって、まず Web browser renderer を基準実装にする。

## 1. 方針

本命は **EPUB unpack + browser HTML viewer + Chrome headless screenshot/PDF raster pipeline** とする。

目標は EPUB reading system を丸ごと作ることではなく、xteink に合うページ画像を安定生成することである。Chrome の CSS Writing Modes / Ruby / OpenType shaping / font fallback / image layout を利用し、自前 Rust は EPUB 展開、manifest/spine 処理、出力パイプライン、XTC/XTCH writer、設定管理に集中する。

## 2. 採用候補

### 2.1 第一候補: 自前軽量 viewer + Chrome headless

構成:

```text
Rust CLI
  -> EPUB unpack
  -> OPF manifest/spine/nav parse
  -> temporary web root
  -> generated reader.html + reader.js + injected CSS
  -> Chrome headless via CDP/Puppeteer/Playwright
  -> page screenshots PNG
  -> threshold/dither
  -> XTC/XTCH
```

利点:

- EPUB 内 XHTML/CSS をそのままブラウザに読ませられる
- `writing-mode: vertical-rl`、`ruby`、縦組み約物、OpenType 縦書き glyph を Chrome に任せられる
- 出力寸法、余白、フォント、背景色、拡大率を制御しやすい
- XTC/XTCH 変換部分は Rust 側で既存仕様に合わせられる

欠点:

- Chrome / Chromium / Node.js または CDP client 依存が増える
- Chrome バージョン差による raster 差分が出る
- EPUB reading system としての pagination は自前制御が必要

### 2.2 Vivliostyle CLI

Vivliostyle は HTML/Markdown/WebPub/EPUB 系の組版に強く、日本語縦書き、ルビ、ページメディア出力の比較対象として有力。CLI は HTML/Markdown から PDF 生成する用途が中心で、ドキュメント上 EPUB / Web Publication も対象に入っている。

採用判断:

- MVP の最速ルートとして `vivliostyle build` で PDF を出し、PDF を PNG に rasterize する案は強い
- ただし PDF rasterizer が別途必要になるため、最終的に直接 PNG screenshot へ行ける自前 viewer と比較する
- 組版品質の参照実装として必ず使う

参考:

- https://docs.vivliostyle.org/en/
- https://docs.vivliostyle.org/en/cli/getting-started/

### 2.3 Readium CSS / Readium Web

Readium CSS は EPUB reading system 向けの reference stylesheet。CJK、縦書き、paged/scrolled view を扱う stylesheet 群があり、EPUB をブラウザで読むための土台として相性がよい。Readium Web は Web Reader toolkit で、EPUB を Web Publication として配信・表示する構成を持つ。

採用判断:

- 自前 viewer には Readium CSS の考え方を取り込む
- そのまま Readium Web を組み込む案は、中長期で検討する
- まずは Readium CSS の injection/pagination モデルを調査し、縦書き EPUB の column/pagination 制御を参考にする

参考:

- https://readium.org/css/docs/CSS02-quickstart.html
- https://readium.org/css/docs/CSS03-injection_and_pagination.html
- https://github.com/readium/readium-css
- https://github.com/readium/web
- https://www.edrlab.org/software/readium-web/

### 2.4 Paged.js / pagedjs-cli

Paged.js は browser 上で paged media を polyfill する OSS。`pagedjs-cli` は Puppeteer を使って HTML を PDF にする。

採用判断:

- EPUB より HTML-to-PDF/book 組版寄り
- `@page`、ページ番号、page break 制御の参考になる
- 日本語 EPUB reading system としては Readium/Vivliostyle より優先度を下げる

参考:

- https://www.pagedmedia.org/paged-js.html
- https://github.com/pagedjs/pagedjs-cli

### 2.5 epub.js / Readium JS viewer / Readk.it / D2Reader

これらは browser-based EPUB reader の参考候補。

- `epub.js`: EPUB を browser で表示する定番 JS library。軽量だが、縦書き日本語と print-grade pagination の品質は要検証
- `readium-js-viewer`: 旧 Readium.js viewer。古いが EPUB reader 実装の参考になる
- `Readk.it`: 軽量 browser reading system。EPUB 全仕様対応より一般的な EPUB の読書体験重視
- `D2Reader`: Readium v2 EPUB reader for web

採用判断:

- UI/読書アプリとしての実装は参考にする
- xteink 固定画像出力では、まず自前 viewer + Chrome automation の方が制御しやすい

参考:

- https://github.com/readium/readium-js
- https://github.com/readium/readium-js-viewer
- https://readk.it/
- https://d-i-t-a.github.io/R2D2BC/

## 3. Chrome Headless 方針

Chrome headless は browser automation の標準的な選択肢で、Puppeteer や ChromeDriver と組み合わせて使われる。Chrome 132 以降では旧 headless は `chrome-headless-shell` として分離されているため、実装では以下をサポートする。

1. `--chrome /path/to/chrome` で明示指定
2. `CHROME_PATH` 環境変数
3. macOS: `/Applications/Google Chrome.app/.../Google Chrome`
4. `chromium`, `google-chrome`, `chrome-headless-shell` を PATH から探索

制御方法は次の順で検討する。

1. Rust CDP client で直接 Chrome DevTools Protocol を叩く
2. Node.js + Puppeteer helper script を Rust から起動
3. Playwright helper script

初期実装は **Node.js + Puppeteer** が最短。Rust バイナリ単体配布よりも、品質と実装速度を優先する。

参考:

- https://developer.chrome.com/docs/chromium/headless
- https://developer.chrome.com/docs/puppeteer
- https://pptr.dev/guides/screenshots

## 4. 出力モデル

### 4.1 直接 screenshot 方式

Chrome viewport を xteink ページサイズに合わせ、viewer 内の仮想ページを 1 ページずつ screenshot する。

```text
page viewport: 480 x 800
deviceScaleFactor: 1
background: white
text color: black
font smoothing: controlled by Chrome
```

利点:

- PNG へ直接出せる
- XTC/XTCH のページ画像へそのまま渡せる
- PDF rasterizer が不要

欠点:

- HTML 側で page viewport ごとの pagination が必要
- long page screenshot ではなく、ページ単位の DOM/scroll/clip 制御が必要

### 4.2 PDF 経由方式

Vivliostyle/Paged.js/Chrome print-to-PDF で PDF を作り、各ページを PNG に rasterize する。

利点:

- paged media と page break は既存ツールに任せられる
- ページ番号、見出し、脚注などを扱いやすい

欠点:

- PDF rasterizer が必要
- anti-aliasing / font embedding / raster 差分の管理点が増える
- XTC 用の 1bit/gray 変換まで遠回り

MVP では直接 screenshot 方式を優先し、PDF 経由は Vivliostyle 比較用に残す。

## 5. EPUB 変換パイプライン

```text
Input EPUB
  -> unzip to temp dir
  -> read META-INF/container.xml
  -> read OPF manifest/spine/metadata
  -> copy assets under local web root
  -> generate publication.json
  -> generate reader.html
  -> launch Chrome headless
  -> JS loads spine XHTML into sandboxed iframe or shadow root
  -> inject base CSS + user CSS
  -> paginate vertical-rl flow
  -> screenshot pages
  -> threshold/dither
  -> write XTC/XTCH
```

### 5.1 EPUB unpack

Rust 側で行う。

- `META-INF/container.xml` から OPF path を取得
- manifest の `href`, `media-type`, `properties` を保持
- spine の順序を保持
- nav.xhtml / NCX は目次メタデータとして保持
- XHTML/CSS/image/font は temp web root に展開
- パス traversal を防ぐ

### 5.2 XHTML 表示

初期実装は spine item を iframe にロードする。

```html
<iframe id="chapter-frame" sandbox="allow-same-origin"></iframe>
```

理由:

- EPUB 内 CSS の相対パスが壊れにくい
- chapter ごとに scroll size / layout size を測りやすい
- script 実行は初期では無効化できる

代替:

- XHTML を fetch して DOMParser で shadow root に流す
- CSS rewrite が必要になるが、ページ分割の制御はしやすい

### 5.3 CSS injection

EPUB の author CSS を尊重しつつ、xteink 用に以下を後段で上書きする。

```css
html, body {
  margin: 0;
  padding: 0;
  background: white;
  color: black;
}

body {
  writing-mode: vertical-rl;
  text-orientation: mixed;
  -webkit-text-size-adjust: 100%;
}

ruby { ruby-position: over; }
rt { font-size: 0.5em; }

img, svg {
  max-inline-size: 100%;
  max-block-size: 100%;
}
```

EPUB の `page-progression-direction="rtl"`、`writing-mode`、`rendition:layout`、`rendition:flow` は設定に反映する。

## 6. Pagination 設計

### 6.1 初期案: CSS columns

Chrome の multi-column layout を使い、1 column = 1 xteink page 相当として扱う。

```css
#flow {
  writing-mode: vertical-rl;
  width: PAGE_WIDTHpx;
  height: PAGE_HEIGHTpx;
  column-width: PAGE_WIDTHpx;
  column-gap: 0;
}
```

ただし Readium CSS docs は vertical writing の pagination で multi-column の挙動に注意点があるとしている。縦書きでは column が y-axis に並ぶなど、期待通りのページ進行にならない可能性があるため、早期に `20e.epub` で検証する。

### 6.2 代替案: chapter iframe scroll clipping

章を `writing-mode: vertical-rl` でレイアウトし、Chrome が作る scrollable overflow を page window ごとに clip して screenshot する。

方針:

- `scrollWidth` / `scrollHeight` を測る
- vertical-rl の overflow direction を実測する
- page index から `clip` または `transform: translate(...)` を計算
- page boundary で本文が切れないよう、後続フェーズで break tuning を入れる

### 6.3 代替案: Vivliostyle/Paged.js PDF

直接 screenshot で page break が安定しない場合、Vivliostyle または Paged.js に pagination を任せ、PDF/HTML page boxes を screenshot する。

判断基準:

- `20e.epub` の縦書き本文が自然に見える
- `ー`、小書きかな、句読点、括弧、ルビが正しい
- page count が入力/設定に対して安定する
- 画像と見出しが大きく崩れない

## 7. CLI 設計

既存 `xtcj` に browser renderer を追加する。

```bash
xtcj browser-render \
  --input 20e.epub \
  --output out-pages-20e-browser \
  --profile x4 \
  --chrome auto \
  --font '/System/Library/Fonts/ヒラギノ明朝 ProN.ttc' \
  --max-pages 20
```

将来:

```bash
xtcj browser-render \
  --input 20e.epub \
  --output out.xtc \
  --profile x4 \
  --format xtc \
  --dither threshold
```

主要オプション:

- `--profile x3|x4|custom`
- `--width`, `--height`
- `--margin`
- `--font`
- `--font-size`
- `--line-height`
- `--theme bw|high-contrast`
- `--renderer chrome|vivliostyle|pagedjs`
- `--chrome auto|/path`
- `--keep-temp`
- `--max-pages`
- `--debug-html`

## 8. 実装フェーズ

### Phase 0: OSS 比較検証

- `20e.epub` を Vivliostyle CLI で PDF 化できるか試す
- Readium CSS を注入した軽量 HTML viewer を作り、Chrome headless screenshot を取る
- Paged.js CLI で縦書き HTML の PDF 出力を試す
- epub.js / D2Reader / Readium Web の採用コストを読む

完了条件:

- `20e.epub` 先頭 5 ページの比較画像がある
- `ー`、小書きかな、句読点、括弧、ルビの見え方を比較できる
- MVP renderer を `chrome-direct` / `vivliostyle-pdf` のどちらで進めるか決める

### Phase 1: Chrome direct MVP

- Rust で EPUB を temp web root に展開
- `reader.html`, `reader.js`, `reader.css`, `publication.json` を生成
- Node/Puppeteer helper を追加
- spine XHTML を iframe で順に表示
- viewport screenshot を PNG 保存

完了条件:

- `20e.epub` の先頭 20 ページが PNG 化できる
- 自前 Rust glyph renderer より明確に縦書きが正しい
- Chrome path auto-detect が macOS で動く

### Phase 2: Pagination 安定化

- vertical-rl overflow direction を自動測定
- page clip 座標を安定化
- chapter boundary / forced page break を扱う
- `page-break-before`, `break-before`, `page-break-after`, `break-after` を尊重
- 画像の page fit を調整

完了条件:

- 同じ Chrome version で page count が deterministic
- `20e.epub` 全体を page PNG に出せる
- 空白ページ、重複ページ、欠落ページを検出できる

### Phase 3: Typography controls

- EPUB CSS を尊重するモードと xteink override モードを分ける
- Japanese font を CSS `@font-face` で明示指定
- `font-feature-settings: "vert", "vrt2"` を試す
- `text-spacing`, `line-break`, `word-break`, `overflow-wrap` を調整
- ruby size / ruby-position を調整

完了条件:

- `ー`、小書きかな、句読点、括弧が Chrome 標準縦組みとして出る
- ルビが本文と重ならない
- xteink で読める濃度と字間になる

### Phase 4: Raster postprocess

- screenshot PNG を grayscale 化
- threshold / ordered dither / Floyd-Steinberg を選択可能にする
- 余白 crop / pad を profile に合わせる
- high contrast XTCH 用変換を入れる

完了条件:

- x4/x3 profile の PNG が既存 viewer で読める品質になる
- Python 版の threshold/dither と比較できる

### Phase 5: XTC/XTCH writer

- 既存 `xtc-format-spec.md` / Python 実装から container 仕様を確定
- PNG pages から XTC を書く
- XTCH variant を書く
- metadata/title/page count を埋める

完了条件:

- Rust/Browser 生成 XTC/XTCH を既存 GUI/端末で開ける
- ページ順、サイズ、濃度が正しい

### Phase 6: GUI integration

- Python GUI から `xtcj browser-render` を呼ぶ
- progress JSON lines を出す
- cancellation は child process kill
- preview 用 `--max-pages` を使う

完了条件:

- GUI で EPUB preview が browser renderer 経由で動く
- GUI から XTC/XTCH 変換が動く
- Chrome が見つからない場合のエラーが分かりやすい

## 9. リスク

- Chrome version 差で page count / glyph raster が変わる
- headless と headful で font rendering が微妙に異なる
- EPUB author CSS が xteink profile と衝突する
- vertical-rl pagination は browser 実装の癖を受ける
- DRM EPUB は対象外
- Node/Puppeteer 同梱の配布サイズが大きい
- PDF 経由に逃がす場合、PDF rasterizer 依存が増える

## 10. 判断基準

Chrome headless renderer を採用する価値は Phase 2 までで判断する。

- `20e.epub` が自然な日本語縦書きで PNG 化できる
- 自前 Rust renderer で問題だった `ー`、小書きかな、句読点、括弧が解消している
- ルビが最低限読める
- page count と画像出力が deterministic
- macOS で Chrome path auto-detect が動く
- XTC/XTCH への後段変換に十分な grayscale PNG が得られる

ここを満たすなら、pure Rust 自前組版は研究/バックアップ扱いに下げ、production path は browser renderer に寄せる。
