# picsort

写真や動画を日付で整理する Go CLI です。コピーが既定で、`-mode move` を指定すると移動します。`-kind` で `photo`、`movie`、`both` を選択できます。

~~~sh
go run . -source /path/to/originals -target ./sorted -dry-run
go run . -source /path/to/originals -target ./sorted -mode copy
~~~

最初の例はファイルを変更せずに配置予定を表示します。日付の判定と配置処理は [main.go](main.go) にあります。
