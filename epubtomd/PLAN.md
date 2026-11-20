# epubtomd — 実装計画 (詳細版)

EPUB を「章ごとの Markdown」へ変換する Go 製 CLI。`ref/epub2md.go` をベースに、LLM (OpenAI) による章判定・整理と画像出力オプションを追加する。

---

## 1. ゴール / 非ゴール

### ゴール
- 1 章 = 1 ファイル (`01_intro.md`, `02_xxx.md`, …) で出力
- 章として独立しない断片 (序文・あとがき・奥付など) は `0_misc.md` に 1 本化
- 「扉」(タイトルだけのページ、表紙、章扉、目次、奥付など) は出力しない
- LLM (OpenAI) が冒頭テキストを読んで `chapter / front / back / skip / merge_prev` を判定
- LLM 用プロンプトは **OpenAI を呼ばずに文字列を組み立てる関数** として独立させ、`go test` で snapshot 検証
- `--images` 指定時のみ画像を `images/` に書き出し、Markdown 内で `![alt](images/xxx.png)` として参照

### 非ゴール
- 脚注 (`epub:type="rearnote" / "noteref"`) の保持 → ref と同じく削除
- EPUB 内部リンク (`#id`, `*.xhtml`) の保持 → テキスト化のみ
- 縦書きやルビの忠実再現 → `html-to-markdown` の既定挙動に任せる
- 既存出力との差分マージ (毎回上書きでよい)

---

## 2. CLI 仕様

```
epubtomd <input.epub> <outdir> [flags]

  --images              画像を出力する (既定: false)
  --model string        OpenAI モデル名 (既定: "gpt-5")
  --min-chars int       章とみなす最小文字数 (既定: 200)
  --merge-head int      LLM に渡す各章冒頭の最大文字数 (既定: 600)
  --no-llm              LLM を使わずヒューリスティックのみで判定
  --dry-run             分類結果だけ stderr に出して書き出さない
  --pad int             採番ゼロ埋め桁数 (既定: 2 → 01, 02; 100章超なら 3)
  --verbose             各 chapter の判定理由を stderr に出力
```

- `OPENAI_API_KEY` を環境変数で受け取る。`--no-llm` 時は不要
- 入力 epub が存在しない / outdir 親が無い場合は即エラー
- outdir は無ければ作る、既存ファイルは上書き
- 終了コード: 成功 0, 引数エラー 2, それ以外 1

---

## 3. 出力レイアウト

```
outdir/
  0_misc.md            ← 章でない断片を結合 (## 元タイトル で区切り)
  01_<title>.md
  02_<title>.md
  ...
  images/              ← --images 指定時のみ
    cover.jpg
    fig01.png
```

`0_misc.md` の中身は:

```markdown
## はじめに

本文…

---

## あとがき

本文…
```

採番は LLM が `chapter` と判定した章だけ進める。`skip / front / back / merge_prev` は採番に影響しない。

---

## 4. ディレクトリ構成

```
epubtomd/
  main.go                       ← CLI 入口
  go.mod
  internal/
    epub/
      epub.go                   ← pamphlet ラッパ + 生 chapter 抽出
      images.go                 ← archive/zip で画像バイナリを取り出す
    convert/
      markdown.go               ← HTML→MD 変換 (ref から移植)
      sanitize.go               ← sanitizeText / sanitizeFilename
    classify/
      types.go                  ← Kind, ChapterStub, Decision
      heuristic.go              ← 文字数・タイトル・パターンマッチ
      prompt.go                 ← プロンプト組立 (公開関数)
      prompt_test.go            ← snapshot テスト
      llm.go                    ← OpenAI 呼び出し (Classify オーケストレーション)
      openai.go                 ← 自前 HTTP クライアント (chat/completions)
      llm_test.go               ← レスポンスパースのテスト
      classify.go               ← 全体オーケストレーション
    writer/
      writer.go                 ← 採番・ファイル出力・misc 結合
      writer_test.go
  testdata/
    pg1513.epub                          ← Project Gutenberg #1513 (Romeo and Juliet)
    pg45304.epub                         ← Project Gutenberg #45304
    History of the Conquest of Mexico.epub
    expected/                   ← --no-llm 実行時の期待出力 (pg1513.epub 基準)
  cmd/
    promptdump/main.go          ← プロンプト確認用 (開発補助)
```

`module` 名は `epubtomd` のまま。`go.mod` に下記を追加:

```
github.com/JohannesKaufmann/html-to-markdown v1.4.0
github.com/PuerkitoBio/goquery v1.8.1
github.com/timsims/pamphlet v0.1.6
```

**OpenAI クライアントは自前** — 画像アップロードなど高度な機能は不要で、`POST /v1/chat/completions` を JSON で叩くだけ。`net/http` + `encoding/json` の薄いクライアントを `internal/classify/openai.go` に置き、外部依存を増やさない。

---

## 5. 主要型

```go
// internal/classify/types.go
type Kind string
const (
  KindChapter   Kind = "chapter"
  KindFront     Kind = "front"      // 序文・献辞・はじめに
  KindBack      Kind = "back"       // あとがき・解説・索引
  KindSkip      Kind = "skip"       // 扉・目次・著者紹介・奥付
  KindMergePrev Kind = "merge_prev" // 直前 chapter の続き
)

type RawChapter struct {
  Index    int    // 0-based, EPUB 内の元の順序
  Title    string // pamphlet が返すタイトル
  HTML     string // xhtml 生
  Markdown string // 変換後 (sanitize 済)
  Images   []ImageRef // 本文中で参照した画像
}

type ImageRef struct {
  EpubPath string // EPUB zip 内のパス (例: OEBPS/images/fig01.png)
  OutName  string // 出力ファイル名 (例: fig01.png) — 衝突時は連番
  Bytes    []byte
}

type ChapterStub struct {
  Index int    `json:"index"`
  Title string `json:"title"`
  Head  string `json:"head"` // 冒頭 N 文字
}

type Decision struct {
  Index int    `json:"index"`
  Kind  Kind   `json:"kind"`
  Title string `json:"title"` // ファイル名用に整えたタイトル ("" なら元のまま)
  Why   string // ログ用、LLM/ヒューリスティックの理由
}
```

---

## 6. パイプライン詳細

### 6.1 EPUB 抽出 (`internal/epub`)

```go
func Open(path string) (*Book, error)
type Book struct {
  Chapters []RawChapter
  zipR     *zip.ReadCloser // images.go で使う
}
func (b *Book) Close() error
func (b *Book) ReadImage(epubPath string) ([]byte, error)
```

- `pamphlet.Open` で章一覧、`chapter.GetContent()` で xhtml
- `archive/zip.OpenReader` で同じファイルを開き直し、画像バイナリを取り出せるようにする
  - pamphlet が画像 API を出していればそれを使う、無ければ zip 直読み
  - 画像参照は `<img src="...">` の相対パスから OPF/manifest 経由で解決
  - 解決が面倒なら **xhtml と同じディレクトリ基準で解決 → 失敗したら manifest を全走査** でフォールバック

### 6.2 HTML → Markdown (`internal/convert`)

```go
type Options struct {
  KeepImages bool
  ResolveImage func(srcAttr string) (outName string, ok bool)
  // src の値を受け取り、出力ファイル名を返す。
  // ok=false なら img を削除。
}
func ToMarkdown(xhtml string, opt Options) (string, error)
```

- ref の `toMarkdown` を改造:
  - `img` の Replacement を Options.KeepImages で分岐
  - 残す場合は `![alt](images/<outName>)` を返す
  - alt は `selec.AttrOr("alt", "")`、空文字なら `""`
- `a` ルールは ref のまま (内部リンクをテキスト化)
- 結果に `sanitizeText` を適用

### 6.3 画像処理

```go
// main.go 側
resolver := func(src string) (string, bool) {
  data, err := book.ResolveImage(currentChapterPath, src)
  if err != nil { return "", false }
  name := uniqueName(filepath.Base(src), seen)
  imageBytes[name] = data
  return name, true
}
```

- `seen map[string]bool` で衝突を検知し、`fig01.png`, `fig01_2.png` のようにリネーム
- 全 chapter 変換後にまとめて `outdir/images/` に書き出し

### 6.4 ヒューリスティック分類 (`classify/heuristic.go`)

```go
func Heuristic(rc RawChapter, minChars int) Decision
```

ルール (上から順に評価、最初にマッチしたもの):

1. `len(rc.Markdown) < minChars`
   → `KindSkip` (理由: "too short")
2. タイトル正規化後に下記いずれかを含む → `KindSkip`
   - `目次`, `Contents`, `Cover`, `Title Page`, `Copyright`, `奥付`, `著者紹介`, `About the Author`, `索引`, `Index`
3. タイトルが `はじめに`, `序`, `序文`, `Preface`, `Foreword`, `Introduction`, `献辞`, `Dedication`
   → `KindFront`
4. タイトルが `あとがき`, `終わりに`, `Afterword`, `Epilogue`, `解説`, `参考文献`, `References`, `Bibliography`
   → `KindBack`
5. タイトルが `第\d+章`, `Chapter\s*\d+`, `\d+\.\s` のいずれかにマッチ
   → `KindChapter`
6. それ以外 → `KindChapter` (本文と仮定、LLM が補正)

### 6.5 LLM 分類 (`classify/llm.go` + `classify/openai.go`)

```go
// openai.go — 自前の薄い HTTP クライアント
type OpenAIClient struct {
  APIKey  string
  Model   string
  BaseURL string // 既定 "https://api.openai.com/v1"
  HTTP    *http.Client
}
type chatReq struct {
  Model          string        `json:"model"`
  Messages       []chatMsg     `json:"messages"`
  ResponseFormat *responseFmt  `json:"response_format,omitempty"`
}
type chatMsg struct {
  Role    string `json:"role"`    // "system" | "user"
  Content string `json:"content"`
}
func (c *OpenAIClient) Chat(ctx context.Context, msgs []chatMsg, schema json.RawMessage) (string, error)

// llm.go — Classify をオーケストレーション
type LLM struct {
  Client *OpenAIClient
}
func (l *LLM) Classify(ctx context.Context, stubs []ChapterStub) ([]Decision, error)
```

- `prompt.BuildSystemPrompt()` と `prompt.BuildUserPrompt(stubs)` を組み合わせる
- `response_format: {"type":"json_schema", "json_schema": ...}` を指定して JSON 強制
- 戻り値は `[]Decision`、`Why` には `"llm"` を入れる
- スキーマ:

```json
{
  "type": "object",
  "properties": {
    "decisions": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["index", "kind"],
        "properties": {
          "index": {"type": "integer"},
          "kind": {"type": "string", "enum": ["chapter","front","back","skip","merge_prev"]},
          "title": {"type": "string"}
        }
      }
    }
  },
  "required": ["decisions"]
}
```

- リトライ: 失敗時 1 回だけ再試行、それでも失敗ならヒューリスティック結果を返す (エラーは stderr 警告)
- 章数が多い場合に備え、内部で 50 章ごとにバッチ分割

### 6.6 プロンプト (`classify/prompt.go`)

```go
func BuildSystemPrompt() string
func BuildUserPrompt(stubs []ChapterStub) string
func BuildClassifyMessages(stubs []ChapterStub) []openai.ChatCompletionMessage
```

System (たたき台、`prompt.go` 内に定数):

```
あなたは EPUB から抽出した章を分類するアシスタントです。
各章のタイトルと冒頭テキストから、以下のいずれかを返してください:

- chapter: 本文の独立した章
- front:   序文・はじめに・献辞・エピグラフ等の前付
- back:    あとがき・解説・参考文献・索引等の後付
- skip:    表紙・扉・目次・コピーライト・著者紹介・奥付など、出力に含めるべきでないもの
- merge_prev: 直前の章の続き (ページ分割や副章など)

ルール:
- タイトルだけで内容がほとんどない章 (扉) は skip
- 本文が短くても、はっきり前付/後付なら front/back に入れる
- 迷ったら chapter
- title フィールドにはファイル名向けに整えたタイトルを返す (記号は最小限)
```

User: `BuildUserPrompt` は

```
以下の章を分類し、JSON で返してください。

[
  {"index":1,"title":"...","head":"..."},
  ...
]
```

`prompt_test.go` で `BuildUserPrompt(fixtureStubs)` の出力を `testdata/expected_user_prompt.txt` と `bytes.Equal` で比較。

### 6.7 オーケストレーション (`classify/classify.go`)

```go
func Classify(ctx context.Context, chapters []RawChapter, opt Options) ([]Decision, error)
```

1. 各 chapter に `Heuristic()` を適用 → 暫定 Decision
2. `opt.NoLLM` なら暫定をそのまま返す
3. ヒューリスティックで `skip` 確定したものは LLM に渡さない (節約)
4. 残りを LLM に投げる
5. LLM の結果でヒューリスティック結果を上書き、`Why` を `"heuristic+llm"` に

### 6.8 書き出し (`internal/writer`)

```go
func Write(outdir string, chapters []RawChapter, decisions []Decision, opt WriteOptions) error
```

擬似コード:

```go
chapNo := 0
var misc []miscPart
for _, d := range decisions {
  rc := chapters[d.Index]
  switch d.Kind {
  case KindChapter:
    chapNo++
    name := fmt.Sprintf("%0*d_%s.md", pad, chapNo, sanitizeFilename(titleOr(d, rc)))
    write(outdir/name, rc.Markdown)
  case KindFront, KindBack:
    misc = append(misc, miscPart{title: titleOr(d, rc), body: rc.Markdown, pos: d.Kind})
  case KindMergePrev:
    appendToLastChapter(rc.Markdown)
  case KindSkip:
    // drop
  }
}
if len(misc) > 0 {
  writeMisc(outdir/"0_misc.md", misc) // front を先頭、back を末尾に並び替え
}
copyImages(outdir/"images", imageBytes)
```

`appendToLastChapter` は最後に書いた `chapNo` のファイルに追記。まだ chapter が無ければ `misc` 行きにフォールバック。

---

## 7. テスト戦略

| 種別 | 対象 | 内容 |
|------|------|------|
| 単体 | `convert.ToMarkdown` | 画像 on/off で出力差。fixture xhtml で snapshot |
| 単体 | `convert.sanitizeFilename` | 既存 ref のテストを移植 |
| 単体 | `classify.Heuristic` | タイトル別・長さ別に表駆動テスト |
| 単体 | `classify.BuildUserPrompt` | snapshot (testdata/expected_user_prompt.txt) |
| 単体 | `classify.parseLLMResponse` | OpenAI 風 JSON → []Decision |
| 統合 | `main` (`testdata/sample.epub`) | `--no-llm --images` で実行し `expected/` と diff |

LLM 呼び出し本体はテストしない (有料 / 不安定)。`llm.go` は薄いラッパに留める。

---

## 8. エラーハンドリング指針

- `epub.Open` 失敗: 即終了 (exit 1)
- 個別 chapter の `GetContent()` / `ToMarkdown` 失敗: warning を stderr に出してスキップ (ref と同じ)
- 画像解決失敗: warning を出して `<img>` を削除に降格
- LLM 失敗: warning を出してヒューリスティック結果で続行
- ファイル書き出し失敗: 即終了 (exit 1)

---

## 9. ロギング

- 既定: 1 行/章 で `[index] kind title -> filename` を stdout に
- `--verbose`: heuristic / llm の判定理由を追加
- `--dry-run`: 上記を出すだけで書き出しゼロ

---

## 10. マイルストーン (実装順)

1. **M1 移植** — `ref/epub2md.go` を `internal/epub` + `internal/convert` + `internal/writer` に分割。CLI は最小限 (`epubtomd in.epub out/`) で従来動作 (全章ファイル化、画像なし)
2. **M2 画像対応** — `--images` 実装。`internal/epub/images.go` で zip 直読み、衝突回避
3. **M3 ヒューリスティック分類** — `classify/heuristic.go` + `0_misc.md` 結合ロジック。`--no-llm` で完結
4. **M4 プロンプト関数** — `classify/prompt.go` + テスト。OpenAI 呼び出しはまだ書かない。`cmd/promptdump` で目視確認できるように
5. **M5 LLM 統合** — `classify/llm.go` + `--model`。失敗時のフォールバック
6. **M6 統合テスト** — 小サンプル EPUB を用意し `testdata/expected/` を整備
7. **M7 仕上げ** — `--dry-run`, `--verbose`, README

各マイルストーンで `go build ./... && go test ./...` が通る状態を維持する。

---

## 11. 確定事項 / 未確定事項

### 確定 (2026-04-29)
- **OpenAI クライアントは自前** — 画像など不要、`net/http` で `chat/completions` を叩く
- **`--pad` 既定 2 桁** (`01_xxx.md`)
- **画像名衝突は `_2`, `_3` 連番** で回避
- **テスト用 EPUB** — `testdata/` に配置済み
  - `pg1513.epub` (Romeo and Juliet, 軽量 → 主要テスト用)
  - `pg45304.epub`
  - `History of the Conquest of Mexico.epub` (大型 → 長尺・章数多めの動作確認用)

### 未確定
1. **モデル名既定値** — `gpt-5` でよいか (要ユーザ環境確認)
2. **`merge_prev` の扱い** — 直前 chapter MD の末尾に追記でよいか / 別ファイルに残すか
3. **`0_misc.md` の見出し** — `## 元タイトル` 区切りでよいか / `---` 水平線も挟むか
4. **`pamphlet` の画像取得 API** — そのまま使えるなら zip 直読みは省略
