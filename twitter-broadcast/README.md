# twitter-broadcast

X の配信動画を収集し、ローカルで文字起こしする Python スクリプト集です。

保存済みの動画から文字起こしする場合は、[pyproject.toml](pyproject.toml) の依存関係を `uv` で解決し、入力パスなどのオプションを確認します。

~~~sh
uv run python transcribe_video.py --help
~~~

[transcribe_video.py](transcribe_video.py) が動画からの文字起こしを担当します。
