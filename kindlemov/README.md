# kindlemov

`input.mov` から全フレームを画像として取り出し、連続して重複しているフレーム群から代表画像だけを残し、必要なら OCR まで流すための小さな Go ツールです。

想定している用途は、Kindle のページ送り動画のような素材から「同じ画面が一定フレーム数続いた区間」だけをキー画像として拾うことです。

## 仕組み

1. `ffmpeg` で動画から全フレームを `shots/` に連番 JPEG で出力します。
2. 隣接フレーム同士の pHash を比較し、同一とみなせる連続 run を作ります。
3. run の長さが `min-run-length` 以上なら、その run の中央フレームをキーとして採用します。
4. `-keys-only -prune` を使うと、条件を満たしたキー画像だけを `shots/` に残します。
5. `ocr` モードでは残った画像に対して OCR を行い、`shots/all.txt` に結合します。

## 前提

- Go 1.22 以上
- リポジトリ直下に `ffmpeg` バイナリがあること
- リポジトリ直下に `ocr` バイナリがあること
- 入力動画はデフォルトで `input.mov`

## ビルド

```bash
go build .
```

## 使い方

### 1. 動画から全フレームを抽出

```bash
go run . -mode extract -input input.mov -shots shots
```

出力先は `shots/%06d.jpg` です。

### 2. 重複 run を調べる

```bash
go run . -mode cluster -shots shots -min-run-length 4
```

主なオプション:

- `-adjacent-threshold`
  連続フレームを同一とみなす pHash 距離。デフォルトは `0` で、完全一致だけを重複扱いします。
- `-min-run-length`
  キーとみなす最小 run 長。たとえば `4` なら、4 フレーム以上連続した重複 run だけがキーになります。
- `-verbose`
  各 run のサイズ、代表画像、範囲を表示します。

### 3. キー画像だけ残す

```bash
go run . -mode cluster -shots shots -min-run-length 4 -keys-only -prune
```

このコマンドは、条件を満たした run の代表画像だけを `shots/` に残します。

### 4. OCR を実行

```bash
go run . -mode ocr -shots shots
```

各画像に対応する `*.jpg.txt` と、結合済みの `shots/all.txt` を生成します。

## まとめて実行

抽出からキー選定まで一気にやる場合:

```bash
go run . -mode pipeline -input input.mov -shots shots -min-run-length 4 -keys-only -prune
```

OCR までまとめてやる場合:

```bash
go run . -mode pipeline -input input.mov -shots shots -min-run-length 4 -keys-only -prune -ocr
```

## いまの挙動で重要な点

- `representative` は「長い重複 run の代表画像」です。
- `min-run-length` を大きくすると、キーとして採用される run は減ります。
- `-keys-only` を付けない場合は、短い run の画像はそのまま残ります。
- `shots/` を使い回すと前回の結果が残るので、やり直すときは先に掃除するのが安全です。

## 入出力の実装

画像の読み込み、動画フレームの生成、外部コマンドの呼び出しを追う場合は [main.go](main.go) を参照してください。まとめて実行する前に、上の単一動画のコマンドでページ順を確認できます。
