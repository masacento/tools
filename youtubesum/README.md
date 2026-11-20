# youtubesum

YouTube の字幕をキャッシュまたは取得し、BAML を使って分割・要約する Go CLI です。ルート CLI は取得した字幕と生成した Markdown をオブジェクトストレージに保存します。

~~~sh
go run . -help
~~~

字幕がキャッシュにない場合は `-transcript-bin` で取得コマンド、`-transcript-dir` で保存先を指定します。モデルとプロンプトは [baml_src](baml_src/)、保存先は `S3_BUCKET_NAME`、`S3_END_POINT`、`S3_REGION` で設定します。S3 への書き込み処理は [s3blob.go](s3blob.go) にあります。
