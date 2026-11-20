# MCP Server

- my owwn MCP server

## youtubeb Package

YouTube動画から以下の情報を取得し、JSON形式で出力する機能を提供します：

### 機能
1. **動画情報取得**: タイトル、説明文の取得
2. **字幕取得**: チャプターごとの字幕（transcript）データの取得
3. **JSON出力**: 取得した情報を構造化したJSON形式で出力

### 入力
- 動画ID（例: "dQw4w9WgXcQ"）

### 出力JSON形式
```json
{
  "metadata": {
    "videoId": "string",
    "title": "string",
    "shortDescription": "string",
    "author": "string",
    "viewCount": "string"
  },
  "transcript": [
    {
      "start": "00:00:00",
      "end": "00:00:05",
      "text": "transcript text",
      "duration": 5.0
    }
  ]
}
```

### 使用方法
```go
video, err := GetVideoWithTranscript("dQw4w9WgXcQ")
if err != nil {
    log.Fatal(err)
}

jsonData, _ := json.MarshalIndent(video, "", "  ")
fmt.Println(string(jsonData))
```

### 技術スタック
- Go Rod: ブラウザ自動化による動画メタデータ取得
- XML パース: YouTube timedtext APIからの字幕データ処理
- slog: 構造化ログ

## tasks
~/Library/Application\ Support/Claude/claude_desktop_config.json

### inspect
```
go build .
npx -y @modelcontextprotocol/inspector ./mcp-server
```

## ソースを読む入口

ツールの登録とサーバー起動は [main.go](main.go) にあり、個別の実装は機能ごとのディレクトリにあります。設計上の背景は [design_doc.md](design_doc.md) を参照してください。

MCP クライアントから `go run .` を起動すると、標準入出力で JSON-RPC をやり取りします。
