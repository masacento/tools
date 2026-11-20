
class Explanation {
  path string
  description string
}

class GitInfo {
  exists bool
  hasUncommitted bool
  userName string
  remoteURL string
  commitCount int
  isOwnProject bool
  recentCommits GitCommit[]
}

class GitCommit {
  hash string
  author string
  date string
  message string
}

function Explain(path: string, tree: string, readme: string, gitInfo: GitInfo) -> Explanation {
  client Cerebras
  prompt #"
これらのPATH、TREE、README、そしてGit情報から、このリポジトリの内容と開発状況を説明してください

    PATH:
    {{ path }}

    TREE:
    {{ tree }}

    README:
    {% if readme %}
{{ readme }}
    {% else %}
    README.md ファイルは存在しません。
    {% endif %}

    GIT情報:
    - Gitリポジトリ: {{ gitInfo.exists }}
    - リモートURL: {{ gitInfo.remoteURL }}
    - Gitユーザー名: {{ gitInfo.userName }}
    - コミット数: {{ gitInfo.commitCount }}
    - 未コミットの変更: {{ gitInfo.hasUncommitted }}
    - 自分のプロジェクト: {{ gitInfo.isOwnProject }}

最近のコミット:
{% for commit in gitInfo.recentCommits %}
    - {{ commit.hash }} - {{ commit.author }} ({{ commit.date }}): {{ commit.message }}
{% endfor %}

上記の情報を基に、プロジェクトの目的、構造、開発状況を分析し、詳細な説明を提供してください。
特にGit情報を考慮して、プロジェクトの成熟度や開発パターンについても触れてください。

回答は以下のJSON形式で提供してください:
{
  "path": "{{path}}",
  "description": "プロジェクトの詳細な説明"
}

{{ ctx.output_format }}
"#
}

test ExplainSimple() {
    functions [Explain]
    args {
      path: "explain"
      tree #"
      .
      ├── baml_client
      │   ├── baml_source_map.go
      │   ├── functions.go
      │   ├── functions_parse.go
      │   ├── functions_parse_stream.go
      │   ├── functions_stream.go
      │   ├── runtime.go
      │   ├── stream_types
      │   │   ├── classes.go
      │   │   ├── type_aliases.go
      │   │   ├── unions.go
      │   │   └── utils.go
      │   ├── type_builder
      │   │   ├── classes.go
      │   │   ├── enums.go
      │   │   └── type_builder.go
      │   ├── type_map.go
      │   └── types
      │       ├── classes.go
      │       ├── enums.go
      │       ├── type_aliases.go
      │       ├── unions.go
      │       └── utils.go
      ├── baml_src
      │   ├── clients.baml
      │   ├── explain.baml
      │   ├── generators.baml
      │   └── summarize.baml
      ├── go.mod
      ├── go.sum
      └── main.go
    "#
      gitInfo: {
        exists: true,
        hasUncommitted: false,
        userName: "John Doe",
        remoteURL: "https://github.com/johndoe/repotidy",
        commitCount: 42,
        isOwnProject: true,
        recentCommits: [
          {
            hash: "a1b2c3d",
            author: "John Doe",
            date: "2023-11-15T10:30:00Z",
            message: "Add git analysis functionality"
          },
          {
            hash: "e5f6g7h",
            author: "Jane Smith",
            date: "2023-11-14T15:45:00Z",
            message: "Update README documentation"
          }
        ]
      }
    }
}
