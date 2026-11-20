# repotidy - リポジトリ構成解析ツール

## 概要

repotidy は、ディレクトリ構造を視覚化し、AI を使用してリポジトリの内容を要約・説明するコマンドラインツールです。BAML を使用して AI との対話を定義し、より詳細なリポジトリ分析を提供します。

## 特徴

- 📁 ディレクトリ構造の視覚化 (ツリー形式)
- 🤖 AI を使用したリポジトリ内容の自動説明と要約
- 🔧 BAML による柔軟な AI プロンプト管理
- 🚀 プロジェクトの素早い理解とドキュメンテーション生成

## インストール

### 前提条件

- Go 1.24.2 以上
- baml-cli (BAML クライアントツール)

### セットアップ

1. リポジトリをクローンします:
```bash
git clone https://github.com/masacento/repotidy
cd repotidy
```

2. 必要な依存関係をインストールします:
```bash
go mod tidy
```

3. BAML クライアントコードを生成します:
```bash
go generate ./...
```

または、以下のコマンドを直接実行します:
```bash
baml-cli generate
```

## 使用方法

基本的な使用方法は以下の通りです:

```bash
go run main.go path/to/analyze
```

例えば、現在のディレクトリを分析するには:
```bash
go run main.go .
```

特定のディレクトリを分析するには:
```bash
go run main.go /path/to/your/project
```

Git分析とディレクトリツリーのみを表示する場合（AI説明を省略）:
```bash
go run main.go --analyze-only path/to/analyze
```

## 出力

ツールは以下の情報を出力します：

1. Git リポジトリの分析情報
   - リポジトリの有無
   - リモート URL
   - Git ユーザー名
   - コミット数
   - 未コミットの変更の有無
   - 自分のプロジェクトかどうか
   - 最近のコミット履歴
2. ツリー形式のディレクトリ構造
3. AI によるリポジトリの説明と要約（--analyze-only を使用しない場合）

## プロジェクト構造

```
.
├── baml_client/          # 生成された BAML クライアントコード
│   ├── functions.go      # AI 対話関数
│   ├── runtime.go        # BAML ランタイム
│   └── types/            # BAML タイプ定義
├── baml_src/              # BAML ソースファイル
│   ├── explain.baml       # リポジトリ説明用プロンプト
│   └── generators.baml    # 生成器定義
├── ostree/               # ディレクトリツリー実装
├── main.go               # メインプログラム
└── README.md             # このファイル
```

## BAML のカスタマイズ

AI の応答をカスタマイズするには、`baml_src` ディレクトリにある `.baml` ファイルを編集します:

- `explain.baml`: リポジトリ説明用のプロンプトを定義
- `summarize.baml`: 要約機能用のプロンプトを定義
- `generators.baml`: コード生成器を定義

ファイルを編集後、変更を適用するには以下を実行してください:
```bash
go generate ./...
```

## 開発時の確認

通常の分析は、ディレクトリ構成と Git の情報を BAML の説明生成に利用します。利用するモデルの接続設定は [clients.baml](baml_src/clients.baml) にあります。 Cerebras を使う場合は、環境変数 `CEREBRAS_API_KEY` を設定してください。ローカルで Git とツリーの出力だけを確認するには、リポジトリ直下で次を実行します。

```sh
go run . --analyze-only .
```
