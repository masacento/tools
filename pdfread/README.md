# pdfread

PDF の目次を表示し、指定した目次の深さで本文を章別に抽出する Go CLI です。PDF の読み込みには go-pdfium の WebAssembly バックエンドを使います。

~~~sh
go run . -toc -level 2 book.pdf
go run . -level 2 book.pdf
~~~

`-toc` は目次のみを表示します。抽出時は PDF のベース名と同名のディレクトリにテキストを書き出します。抽出範囲の判定は [chapter.go](chapter.go) にあります。
