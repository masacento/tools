# honyaku

EPUB を分解し、チャンク単位で翻訳して EPUB に再構築する Go CLI です。工程を分けて、用語表の作成や翻訳済み原稿の lint も実行できます。

~~~sh
go run ./cmd/honyaku unpack book.epub -o ./work
go run ./cmd/honyaku blocks ./work
~~~

`translate` は分解・翻訳・再構築をまとめて実行します。翻訳 API の認証には `HONYAKU_API_KEY` または `OPENAI_API_KEY` を設定します。プロンプト、用語、段落の扱い、縦書きなどの設定は [profile.example.yml](profile.example.yml) を参照してください。`-profile` または `HONYAKU_PROFILE` でファイルを指定します。
