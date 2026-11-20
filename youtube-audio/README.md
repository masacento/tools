# youtube-audio

YouTube の音声取得、文字起こし、区間の分割を扱うスクリプト集です。

```
uvx yt-dlp -f bestaudio --extract-audio --audio-format m4a \
  -o "y9JtCCZP2MQ.m4a" "https://www.youtube.com/watch?v=y9JtCCZP2MQ"
uvx parakeet-mlx "sttick=0.mp3"
```
https://www.youtube.com/watch?v=19HDQ9HppOA&sttick=0

uvx yt-dlp -f "bv*[height<=1080]+ba/b[height<=1080]" https://www.youtube.com/watch?v=D1O2geDnvZY

## スクリプト構成

[yt-download.py](yt-download.py) が取得、[whisper.py](whisper.py) と [whisper_mlx.py](whisper_mlx.py) が文字起こしの実験、[split_by_times.py](split_by_times.py) が時間範囲での分割を扱います。Python の依存関係は [pyproject.toml](pyproject.toml) にあります。
