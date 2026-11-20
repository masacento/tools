# YouTube要約ビューア - Cloudflare Worker アプリ計画

## 概要

`blobs/`ディレクトリのYouTube要約MarkdownをシンプルにWeb表示するCloudflare Workerアプリ。

## 機能

1. **トップページ** (`/`) - 最新の要約一覧
2. **個別ページ** (`/view/*`) - 要約の詳細表示

## アーキテクチャ

```
Cloudflare Worker
       │
       ▼
Cloudflare R2 (S3互換)
  youtube/YYYY/M/D/タイトル.md
```

## 技術スタック

| コンポーネント | 選定 |
|--------------|------|
| ランタイム | Cloudflare Workers |
| ストレージ | Cloudflare R2 |
| フレームワーク | Hono |
| Markdown変換 | marked |
| スタイル | インラインCSS |

## ディレクトリ構造x

```
webapp/
├── src/
│   └── index.ts      # 全ての処理をここに記述
├── wrangler.toml
├── package.json
└── tsconfig.json
```

## 実装内容

### ルート

```typescript
GET /           → 最新一覧ページ（HTML）
GET /view/:path → 個別要約ページ（HTML）
```

### index.ts 概要

```typescript
import { Hono } from 'hono'
import { marked } from 'marked'

type Bindings = { BUCKET: R2Bucket }
const app = new Hono<{ Bindings: Bindings }>()

// トップページ: R2からファイル一覧取得 → HTML生成
app.get('/', async (c) => {
  const list = await c.env.BUCKET.list({ prefix: 'youtube/' })
  // 日付降順でソート、一覧HTML生成
})

// 個別ページ: R2からMarkdown取得 → HTML変換
app.get('/view/*', async (c) => {
  const path = c.req.path.replace('/view/', '')
  const obj = await c.env.BUCKET.get(`youtube/${path}`)
  const md = await obj.text()
  const html = marked(md)
  // ページHTML生成
})

export default app
```

## 設定ファイル

### wrangler.toml

```toml
name = "youtube-summary"
main = "src/index.ts"
compatibility_date = "2024-01-01"

[[r2_buckets]]
binding = "BUCKET"
bucket_name = "youtube-summaries"
```

### package.json

```json
{
  "scripts": {
    "dev": "wrangler dev",
    "deploy": "wrangler deploy"
  },
  "dependencies": {
    "hono": "^4",
    "marked": "^12"
  },
  "devDependencies": {
    "@cloudflare/workers-types": "^4",
    "typescript": "^5",
    "wrangler": "^3"
  }
}
```

## セットアップ手順

1. R2バケット作成
   ```bash
   wrangler r2 bucket create youtube-summaries
   ```

2. データアップロード
   ```bash
   # blobs/の内容をR2にアップロード
   for file in blobs/**/*.md; do
     wrangler r2 object put "youtube-summaries/youtube/${file#blobs/}" --file="$file"
   done
   ```

3. 開発・デプロイ
   ```bash
   cd webapp
   npm install
   npm run dev      # ローカル開発
   npm run deploy   # デプロイ
   ```

## 実装タスク

1. [ ] `webapp/`ディレクトリ作成、package.json、wrangler.toml、tsconfig.json
2. [ ] `src/index.ts` 実装（一覧・個別ページ）
3. [ ] R2バケット作成・データアップロード
4. [ ] 動作確認
