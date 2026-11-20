# epubread

EPUB の XHTML を章ごとに Markdown に変換する Go パッケージです。[epub2md.go](epub2md.go) の `NewEpubToMarkdown` で EPUB のパス、出力先、章の最小長を指定し、`ConvertToMarkdownFiles` で書き出します。短い章はスキップされ、出力名には章番号と見出しが入ります。

~~~sh
go build ./...
~~~

[cmd/removecodefence.go](cmd/removecodefence.go) には Markdown のコードフェンスを除去する別のコマンドがあります。
