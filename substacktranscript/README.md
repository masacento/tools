# Substack Transcript Downloader

go-rodを使用してSubstackのポッドキャスト/動画URLから自動的にtranscription.jsonファイルを取得し、構造化された形式で転写内容を表示するGoプログラムです。

## 機能

- **自動URL検出**: SubstackページからAWS署名付きtranscription.json URLを自動検出
- **ファイルダウンロード**: 検出されたURLからJSONファイルをダウンロード
- **構造化出力**: 話者別に整理された読みやすい転写内容を表示
- **エラーハンドリング**: 包括的なエラー処理とログ機能

## 必要な環境

- Go 1.24.2以上
- ブラウザ（Chromeが推奨）

## インストール

```bash
git clone <repository-url>
cd substacktranscript
go mod tidy
```

## 使用方法

### SubstackのURLから転写を取得

```bash
go run . "https://www.conspicuouscognition.com/p/ai-sessions-1-ai-a-normal-technology"
```

### ローカルファイルから転写を読み込み

```bash
go run . transcription.json
```

### デフォルト（ローカルファイル）

```bash
go run .
```

## 出力例

```
2025/09/19 09:47:39 URL mode: https://www.conspicuouscognition.com/p/ai-sessions-1-ai-a-normal-technology
2025/09/19 09:47:39 Accessing URL: https://www.conspicuouscognition.com/p/ai-sessions-1-ai-a-normal-technology
2025/09/19 09:47:48 Page loaded, searching for transcription data...
2025/09/19 09:47:48 Found Substack transcription URL: https://substackcdn.com/video_upload/post/...
2025/09/19 09:47:48 Downloading from: https://substackcdn.com/video_upload/post/...
2025/09/19 09:47:50 Transcription downloaded and saved to: downloaded_transcription.json
2025/09/19 09:47:50 Reading transcription file: downloaded_transcription.json

=== TRANSCRIPTION OUTPUT ===
SPEAKER_00: こんにちは、今日は...

SPEAKER_01: ありがとうございます...
```

## 技術的詳細

### アーキテクチャ

プログラムは以下の主要コンポーネントで構成されています：

1. **ブラウザ自動化** (`go-rod`): Substackページにアクセスしてtranscription.json URLを検索
2. **URL検出**: 正規表現を使用してAWS署名付きURLパターンを検出
3. **ファイルダウンロード**: HTTP GETリクエストでJSONファイルを取得
4. **データ解析**: JSONデータをパースして話者別に整理

### URL検出パターン

プログラムは以下のURLパターンを検出します：

```
https://substackcdn.com/video_upload/post/{post_id}/{uuid}/{timestamp}/transcription.json?{query_params}
```

### 依存関係

```go
require (
    github.com/go-rod/rod v0.116.2
)
```

## データ構造

### Transcription型

```go
type Transcription []struct {
    Start   float64 `json:"start"`
    End     float64 `json:"end"`
    Text    string  `json:"text"`
    Words   []Word  `json:"words"`
    Speaker string  `json:"speaker,omitempty"`
}
```

### Word型

```go
type Word struct {
    Word    string  `json:"word"`
    Start   float64 `json:"start"`
    End     float64 `json:"end"`
    Score   float64 `json:"score"`
    Speaker string  `json:"speaker,omitempty"`
}
```

## トラブルシューティング

### よくある問題

1. **403エラー**: AWS署名付きURLの有効期限が切れている可能性があります。プログラムを再実行してください。

2. **ブラウザが起動しない**: Chromeがインストールされているか確認してください。

3. **転写データが見つからない**: 指定されたSubstackページに音声/動画コンテンツが含まれていない可能性があります。

### デバッグ

詳細なログを確認するには、プログラムの出力を確認してください。各ステップの進行状況が表示されます。

## ライセンス

このプログラムはオープンソースです。

## 貢献

バグ報告や機能追加の提案は、GitHubのIssueでお知らせください。

## 注意事項

- このツールは教育および研究目的で作成されています
- Substackの利用規約に従って使用してください
- 転写データの著作権は元のコンテンツ作成者に帰属します

## ソースとテストデータ

書き出しと取得の処理は [main.go](main.go) にあり、入力のサンプルは [testdata](testdata/) にあります。CLI に渡す投稿 URL と出力形式は、上の使用例を参照してください。
