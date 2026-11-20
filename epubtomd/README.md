# epubtomd

EPUB を読み込み、章ごとの Markdown を生成する Go CLI です。XHTML を変換した後、短い断片の章へのまとめ方を LLM で判定します。

~~~sh
go run . -images book.epub ./converted
~~~

変換には `OPENAI_API_KEY` を設定します。モデルは `-model` または `OPENAI_MODEL` で指定でき、画像が不要なら `-images` を省きます。出力先の親ディレクトリを先に作成してください。設計メモは [PLAN.md](PLAN.md) にあります。
