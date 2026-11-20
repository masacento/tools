# photosize

ディレクトリを再帰的に走査し、ファイルの件数とサイズを写真・動画・その他に分けて集計する Go CLI です。分類は拡張子に基づきます。

~~~sh
go run . "$HOME/Pictures/Photos Library.photoslibrary/originals"
~~~

引数を省略した場合は [main.go](main.go) 内の固定パスが使われます。読み取りエラーのある項目は走査時にスキップされるため、集計したいディレクトリを読めることを確認してください。
