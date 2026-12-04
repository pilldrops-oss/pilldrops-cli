[English](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.md) · [Español](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.es.md) · [Português](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.pt-BR.md) · [Deutsch](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.de.md) · [Français](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.fr.md) · **日本語**

# pilldrops CLI

[PillDrops](https://github.com/pilldrops-oss/pilldrops) のコマンドラインです。PillDrops
は、信頼できないコードを隔離された microVM で実行するセルフホスト型のエンジンです。
サンドボックスの作成、コマンドの実行、本物のシェルを開く、ファイルの移動、ポートの公開ができ、
そのすべてを MCP 経由で AI エージェントから操作できます。

## インストール

```bash
npm install -g @pilldrops/cli       # fetches the binary for your platform
# or download pilldrops_<os>_<arch> from the latest release:
curl -fsSL -o pilldrops https://github.com/pilldrops-oss/pilldrops-cli/releases/latest/download/pilldrops_linux_amd64
chmod +x pilldrops
# or build it:
go install github.com/pilldrops-oss/pilldrops-cli/cmd/pilldrops@latest
```

macOS、Linux、Windows の amd64 と arm64 に対応しています（`pilldrops_windows_amd64.exe`）。macOS と Linux では、`pilldrops upgrade`
でバイナリを最新リリースに置き換えられます。

## サーバーに接続する

```bash
pilldrops login                              # asks for the server and the key
pilldrops whoami
```

ターミナルでは、`login` がサーバーの URL を尋ね、キーの発行場所
（`<server>/dashboard` の API keys）を案内し、キーを画面に表示せずに読み取ります。
サーバーで確認し、受け入れられた場合にのみ保存します。拒否されたキーは終了コード 3
で終了し、何も保存しません。スクリプトやターミナルのない環境では、キーを自分で渡してください。
その場合、`--key` なしの `login` は待たずに終了コード 2 で終了します。

```bash
pilldrops login --api-url http://localhost:8080 --key "$(cat /var/lib/sandboxd/bootstrap.key)"
```

サーバーのデフォルトは `http://localhost:8080` で、エンジンのクイックスタートがここで
サーバーを起動します。`--api-url` または `PILLDROPS_API_URL` / `PILLDROPS_API_KEY`
は、`~/.sandforge/config.json` に保存されたログイン情報より優先されます。

## 使い方

```bash
pilldrops sandbox create --template python-3.11
pilldrops exec <id> -- python3 -c 'print(6*7)'
pilldrops connect <id>                       # a real PTY: editors, REPLs, installers
pilldrops start <id> --port 8000 -- python3 -m http.server 8000
pilldrops sandbox open <id>                  # the preview in a browser
pilldrops sandbox pause <id> && pilldrops sandbox resume <id>
pilldrops sandbox rm <id> --confirm
```

`pilldrops --help` ですべてのコマンドを一覧できます。`--json` で出力が機械可読になり、
終了コードは安定しています（0 成功、1 エラー、2 使い方の誤り、3 未認証。`exec`
はリモートコマンドの終了コードで終了します）。stdin がターミナルでない限り確認を求めないため、
スクリプトやエージェントから安全に呼び出せます。`pilldrops ai` は AI
エージェント向けに書かれたガイドを表示します。

## シェル

`pilldrops shell`、またはターミナルで引数なしの `pilldrops` を実行すると、`pilldrops> `
プロンプトが開き、ここにあるすべてのコマンドを実行できます。必要なら先にログインします。
クォートとバックスラッシュは POSIX シェルと同じように扱われますが、展開は一切行われません。
`help` でコマンドを一覧でき、`exit`、`quit`、Ctrl-D で終了します。Ctrl-C
は実行中のコマンドを止めるか、プロンプトでは入力中の行を破棄します。失敗したコマンドはエラーを表示するだけです。
各コマンドは別プロセスで実行されるため、`connect` からはターミナルを元の状態に戻してプロンプトに戻ります。
これは人間向けの機能です。スクリプトやエージェントはコマンドを直接実行してください。
`pilldrops shell <id>` は引き続き `connect <id>` を意味します。

## API が提供するその他の機能

```bash
pilldrops volume create data --size-mb 1024  # a disk that outlives its sandbox
pilldrops sandbox create --volume <vol-id>:/data
pilldrops agent ask <id> 'fix the failing test' --wait   # exits 1 unless the turn succeeded
pilldrops agent ask <id> 'fix the failing test' --repo https://github.com/you/app --wait   # its own clone and branch
pilldrops agent pr <id> <chat> --draft   # the chat id is the turn id the ask printed
pilldrops agent events <id> -f
pilldrops agent token create <id> --scope agent:read --ttl 3600
pilldrops cron create <id> '0 3 * * *' 'make backup' --name nightly
pilldrops webhook add https://example.com/hook --event sandbox.created --event sandbox.ended
pilldrops function create hello --start 'python3 main.py' --port 8000 --file main.py
pilldrops function update hello --idle-timeout 300 --public   # only the flags given change
pilldrops function deployments hello && pilldrops function rollback hello <deployment-id>
pilldrops function rename hello greet   # the old invoke URL keeps working for 7 days
pilldrops project list
pilldrops thread list
pilldrops sandbox integrations <id> add github --env GITHUB_PERSONAL_ACCESS_TOKEN=...
pilldrops chat <id> 'what is running?'
pilldrops chat-link <id> --read-only
pilldrops channels <id>
pilldrops audit --limit 20
```

`pilldrops api` を使うと、専用のコマンドがない `/v1` ルートにも、保存済みの認証情報と同じ終了コードでアクセスできます。

```bash
pilldrops api GET /v1/whoami
pilldrops api PATCH /v1/projects/<id> --data '{"name":"renamed"}'
echo '{"cap_usd":5}' | pilldrops api PATCH /v1/sandboxes/<id>/agent/budget --data -
```

`/v1/members` と `/v1/orgs` は意図的に API キーを受け付けません。これらにはダッシュボードを使ってください。

## AI エージェント向け（MCP）

```bash
claude mcp add pilldrops -- pilldrops mcp
```

`pilldrops mcp` は、保存済みのログイン情報を使い、プラットフォームを stdio 上の MCP
ツールとして提供します。`pkg/mcp` は同じサーバーをライブラリにしたもので、
組み込みたいサーバー向けに HTTP トランスポートを備えています。

## CLI が送る情報

すべてのリクエストに `User-Agent: pilldrops-cli/<version> (<os>/<arch>)` が付きます。
コーディングエージェントが CLI を実行しているときは ` agent/<name>`（例:
`agent/claude-code`）が加わり、`sandbox create` には `cli-agent` の印が付きます。
これでサービスはエージェントの実行とあなた自身の実行を区別できます。
エージェント名は `AI_AGENT` または `AGENT` から、なければ Claude Code、Cursor、
Gemini CLI、Codex が設定する変数から読み取ります。`AI_AGENT=0` を設定すると
エージェント名は送られません。お使いのマシンについてそれ以外の情報は加わりません。

## 構成

- `cmd/pilldrops` — CLI 本体です。バージョンは `internal/cli/version.go` にあり、
  `pkg/mcp.ServerVersion` と揃えておいてください。
- `pkg/mcp` — MCP サーバーです。
- `npm/` — `@pilldrops/cli` パッケージで、バイナリをダウンロードするランチャーです。

リリース: `vX.Y.Z` のタグを打つと、リリースワークフローが 4 つのバイナリと
`SHA256SUMS` をビルドします。

## ライセンス

[MIT](LICENSE).
