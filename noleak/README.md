# noleak

Betterleaksで検出したsecretを、ローカルLLMの説明を見ながら1件ずつ整理するツールです。ObsidianのMarkdownからファイル名・日付・タイトルを取り出し、退避するメモの内容を表示します。

## 必要なもの

- Go 1.27.2以降
- Betterleaks v2（`betterleaks` コマンド）
- モデルをロードしたllama.cppのAPIサーバー
- macOSまたはLinux
- Python 3（ダミーノートを生成する場合のみ）

LLMの既定の接続先は `http://192.168.1.60:12345/v1` です。secretの実値と元ノートの文脈を、このAPIに送ります。

## 通常の使い方

リポジトリのディレクトリで実行します。

```sh
go build -o noleak ./cmd/noleak
```

まず、対象のVaultをスキャンします。`--root` は整理したいノートのディレクトリ、`--data` は退避先・作業状態の保存ディレクトリです。`--data` は `--root` の外に置いてください。

```sh
./noleak scan \
  --root "/path/to/ObsidianVault" \
  --data "/path/to/noleak-data"
```

同じ `--root` と `--data` を指定してWebアプリを起動します。

```sh
./noleak serve \
  --root "/path/to/ObsidianVault" \
  --data "/path/to/noleak-data" \
  --llm "http://192.168.1.60:12345/v1"
```

ブラウザで **http://127.0.0.1:8765** を開きます。`serve` は保存済みの結果を開くコマンドなので、初回は先に `scan` または `import` を実行します。

## 画面での操作

LLM判定はバックグラウンドの別キューで1件ずつ自動実行され、結果が画面に反映されます。ブラウザを閉じても、サーバーが動いていれば判定は続きます。

画面にはsecretの実値、前後の内容、判定結果、退避するメモのタイトル・日付・説明・元ファイルのフルパス・保存先が表示されます。「書き込むMarkdown」で保存内容も確認できます。

| 操作 | 動作 |
| --- | --- |
| 退避して削除 | 表示したMarkdownとTSVを保存し、読み戻して照合してから、元ノートのsecret部分を `[REMOVED_SECRET]` に置換します。LLM判定が終わると押せます。 |
| 保存せず削除 | MarkdownやTSVに退避せず、元ノートのsecret部分を `[REMOVED_SECRET]` に置換します。 |
| 保留 | 元ノートを変更せず、次の未処理項目へ進みます。未処理がなくなると「保留を確認」から再開できます。 |

ボタンを押すと確認ダイアログなしで実行し、次の1件に進みます。画面の「削除」はsecret部分の置換です。元ノートのファイル自体は残ります。

置換文字列 `[REMOVED_SECRET]` と、その内側の `REMOVED_SECRET` は検出結果から除外します。同じファイルに別のsecretがある場合は、そのsecretを引き続き検出します。既存キュー内の置換文字列もサーバーの再起動時に除外します。

判定が失敗した場合は、表示される「再試行」でキューに戻せます。

## 退避先とメモの内容

`--data` に指定したディレクトリに保存します。

| 保存先 | 内容 |
| --- | --- |
| `notes/<元ノート名>-<ID先頭8文字>.md` | 1件ごとのObsidian用Markdown。タイトル・元ノートの日付・ファイル名・フルパス・元タイトル・secretと、何のsecretかという説明。 |
| `vault.tsv` | secretの元の値、照合用SHA-256、説明、元ノートの情報、退避時刻など。元の値を直接コピーし、読み戻して完全一致を確認します。 |
| `reviews.md` | LLM判定と操作の記録。判定の完了時にも追記します。 |
| `state.json` | 未処理・保留・処理済みの状態と判定結果。再起動時に読み込みます。 |
| `transaction.json` | 退避・除去の途中状態。処理中に作成し、完了時に削除します。 |

退避メモの本文は、何のシークレットかという説明だけです。用途・リスクの別セクションは書きません。

```markdown
---
title: "GitHubリリース用トークン"
date: "2026-09-04"
source_file: "2026-09-04 GitHub リリースの自動化.md"
source_path: "/path/to/ObsidianVault/2026-09-04 GitHub リリースの自動化.md"
source_title: "GitHub リリースの自動化"
secret: "<検出した元の値>"
---

# GitHubリリース用トークン

## 説明

GitHubのPersonal Access Tokenです。リリース用リポジトリへのタグとリリースノートの登録に使われています。
```

メモの `date` は元ノートの日付です。frontmatterの `date`、`created` などを優先し、なければファイル名先頭の `YYYY-MM-DD`、それもなければファイルの更新日時を使います。退避した時刻はTSVの `saved_at` に別途記録します。

元タイトルはMarkdownのfrontmatterの `title`、なければ見出しから取得します。

## ダミー10件で試す

実際のサービスの形式に似せたキーを含む、Obsidianのノート10件を生成できます。キーはローカルで生成した試験用の値です。通常のBetterleaksルールで検出し、サービスへの有効性確認は行いません。

初回だけ実行します。既に同名のノートがある場合、生成スクリプトは上書きせず停止します。

```sh
python3 scripts/create-demo.py
```

```sh
./noleak scan \
  --root ./examples/obsidian-vault \
  --data ./.noleak-obsidian

./noleak serve \
  --root ./examples/obsidian-vault \
  --data ./.noleak-obsidian \
  --llm http://192.168.1.60:12345/v1
```

この場合の退避先は **`.noleak-obsidian/notes/`**、TSVは **`.noleak-obsidian/vault.tsv`** です。生成したノート・退避データ・実行ファイルはGitの管理対象から除外しています。

## 既存のBetterleaks出力を読み込む

filesystemスキャンのJSON・JSONLを読み込めます。secretの実値が必要なので、レポート生成時は `--redact` を付けません。

```sh
betterleaks filesystem "/path/to/ObsidianVault" \
  --output "/path/to/findings.json" \
  --silent --exit-code=0 \
  --validate=false --analyze=false \
  --max-decode-depth=0 --max-archive-depth=0

./noleak import \
  --root "/path/to/ObsidianVault" \
  --data "/path/to/noleak-data" \
  --report "/path/to/findings.json"
```

その後、同じ `--root` と `--data` で `serve` を起動します。`serve --report <レポート>` で読み込みと起動をまとめることもできます。

## 主なオプション

`scan`・`import`・`serve` で共通のオプションです。各コマンドで使うものを指定します。

| オプション | 意味・既定値 |
| --- | --- |
| `--root` | スキャン対象。既定は現在のディレクトリ。 |
| `--data` | 退避先・状態保存先。省略するとOSのユーザー設定ディレクトリ配下の `noleak/<対象パスのハッシュ>`。起動時に実際の保存先を表示します。 |
| `--llm` | llama.cppのbase URL。既定は `http://192.168.1.60:12345/v1`。localhostまたはプライベートIPを指定します。 |
| `--model` | モデル名。省略すると `/models` の先頭のモデルを使います。 |
| `--addr` | Webアプリの待受先。既定は `127.0.0.1:8765`。loopback IPのみ指定できます。 |
| `--betterleaks` | Betterleaksの実行ファイル。既定は `betterleaks`。 |
| `--config` | Betterleaksの設定ファイル。 |
| `--exclude` | 除外するファイル・ディレクトリのパターン。繰り返し指定できます。`.obsidian` は標準で全階層から除外します。 |
| `--report` | 読み込むJSON・JSONLレポート。 |
| `--replace` | 旧状態を `--data/state-backups/` にバックアップし、新しいスキャン・読み込み結果に置き換えます。 |

LLM APIの認証が必要なら、環境変数 `NOLEAK_LLM_API_KEY` を設定します。Bearerトークンとして送信します。

除外パターンは `*`・`?`・`**` に対応します。`.obsidian` や `*.tmp` のように `/` を含まない指定は全階層に適用し、`private/**` のような指定は対象ディレクトリからの相対パスに適用します。スキャン前に除外し、既存レポートの読み込み時にも除外します。指定は保存先に記録され、次回起動時も引き継ぎます。

```sh
./noleak scan \
  --root /Users/Shared/Workspace/github.com/masacento/journal \
  --data /Users/Shared/Workspace/vault/.rescan \
  --exclude '.obsidian/**' \
  --exclude 'cache/**'
```

## 停止・再開と再スキャン

- ターミナルの `Ctrl+C` でサーバーを停止します。同じ `--root` と `--data` で `serve` を起動すると再開できます。
- 同じ `--data` を使うプロセスは1つだけ起動できます。`scan` や `import` の実行前には、その保存先を使っているサーバーを停止してください。
- 未処理・保留があっても `--replace` を付けると再スキャンできます。旧状態を `--data/state-backups/` に保存してから新しい結果に置き換えます。退避済みのMarkdown・TSV・操作記録はそのまま残ります。`--replace` を省略した場合は未処理・保留があると停止します。
- スキャン後に元ファイルが変更されている場合は、除去を停止します。変更を確認し、必要なら別の `--data` で再スキャンしてください。
- 自動編集は20 MiB以下の通常ファイルが対象です。位置を特定できない検出やエンコードされた値などは、画面に理由を表示します。

## テスト

```sh
go test ./...
```

## 実装と検証用データ

CLI は [cmd/noleak](cmd/noleak/)、検出結果の処理と画面制御は [internal/noleak](internal/noleak/) にあります。挙動を確かめる場合は上のダミー用手順と [examples](examples/) を参照してください。
