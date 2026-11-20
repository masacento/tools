# xtcj

EPUB をページ画像に変換して XTC を作成する Rust CLI です。

## 変換の例

```sh
cargo run -- render --input 20e.epub --output out-pages-20e --profile x4 --font '/System/Library/Fonts/ヒラギノ明朝 ProN.ttc'
```

PNG pages are written to the output directory, and an XTC file is written next to it with the
same base name, for example `out-pages-20e.xtc`.

```sh
cargo run -- vivliostyle-render \
  --input 20e.epub \
  --output viv-rust-pages-1bit-threshold \
  --viv-size 180mm,300mm \
  --page-margin-horizontal 2mm \
  --page-margin-vertical 4mm \
  --font-size 240% \
  --line-height 0.9 \
  --dither threshold \
  --threshold 190 \
  --max-pages 100
```

```sh
cargo run -- vivliostyle-render \
  --input 20e.epub \
  --output viv-rust-pages-1bit-threshold \
  --viv-size 180mm,300mm \
  --page-margin-horizontal 0mm \
  --page-margin-vertical 4mm \
  --font-size 240% \
  --line-height 0.8 \
  --dither atkinson
```

## 実行環境と参照資料

`cargo run -- --help` でサブコマンドを確認できます。上の例は EPUB をページ画像に変換し、XTC を生成する処理です。Vivliostyle を使う経路は [WEBBROWSER_RENDER.md](WEBBROWSER_RENDER.md)、出力コンテナの仕様は [xtc-format-spec.md](xtc-format-spec.md) を参照してください。
