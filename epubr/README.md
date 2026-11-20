# epubr

EPUB と PDF を開く Rust / Dioxus Desktop 製のリーダーです。EPUB は Bibi、PDF は PDF.js をアプリ内の WebView で表示します。

## 起動

~~~sh
cargo run
cargo run -- /path/to/book.epub
cargo run -- /path/to/document.pdf
~~~

引数で開くファイルを指定できます。起動画面からもファイルを選べます。

## macOS アプリのビルド

Apple Silicon 向けのアプリバンドルは次のコマンドで生成します。

~~~sh
bash scripts/build-macapp.sh
~~~

生成先は `target/release/bundle/epubr.app` です。ファイル関連付けの定義は [Info.plist](macos/Info.plist) にあります。

## 実装の入口

- [src/epub](src/epub/) と [src/pdf](src/pdf/) に各形式の読み込み処理があります。
- [src/components](src/components/) にファイル選択と閲覧画面があります。
- [assets](assets/) に Bibi と PDF.js の配布ファイルがあります。
