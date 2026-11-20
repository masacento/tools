# pdfr

PDF の先頭ページを Hayro でラスタライズし、GPUI のウィンドウで表示する Rust の試作です。PNG に書き出すサンプルもあります。

## 実行

~~~sh
cargo run -- /path/to/document.pdf
cargo run --example render -- /path/to/document.pdf rendered.png
~~~

PNG 出力例で出力先を省略すると、カレントディレクトリの `output.png` に書き込みます。GUI と PNG 出力はいずれも第1ページを縦横2倍でレンダリングします。

ウィンドウ側の実装は [src/main.rs](src/main.rs)、PNG 出力は [examples/render.rs](examples/render.rs) にあります。
