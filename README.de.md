[English](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.md) · [Español](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.es.md) · [Português](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.pt-BR.md) · **Deutsch** · [Français](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.fr.md) · [日本語](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.ja.md)

# pilldrops CLI

Die Kommandozeile für [PillDrops](https://github.com/pilldrops-oss/pilldrops),
eine Engine zum Selbst-Hosten, die nicht vertrauenswürdigen Code in isolierten
microVMs ausführt. Erstelle Sandboxes, führe Befehle aus, öffne eine echte Shell,
verschiebe Dateien, gib Ports frei und steuere das Ganze per MCP aus einem
KI-Agenten.

## Installation

```bash
npm install -g @pilldrops/cli       # fetches the binary for your platform
# or download pilldrops_<os>_<arch> from the latest release:
curl -fsSL -o pilldrops https://github.com/pilldrops-oss/pilldrops-cli/releases/latest/download/pilldrops_linux_amd64
chmod +x pilldrops
# or build it:
go install github.com/pilldrops-oss/pilldrops-cli/cmd/pilldrops@latest
```

macOS, Linux und Windows, amd64 und arm64 (`pilldrops_windows_amd64.exe`). Unter macOS und Linux ersetzt `pilldrops upgrade` das Binary durch
das neueste Release.

## Mit deinem Server verbinden

```bash
pilldrops login                              # asks for the server and the key
pilldrops whoami
```

Im Terminal fragt `login` nach der Server-URL, sagt dir, wo du einen Key erzeugst
(`<server>/dashboard`, API keys), liest den Key ohne Echo ein, prüft ihn beim
Server und speichert ihn nur, wenn er akzeptiert wird; ein abgelehnter Key endet
mit Exit-Code 3 und speichert nichts. Für Skripte oder überall ohne Terminal
übergibst du den Key selbst: dort endet `login` ohne `--key` mit Exit-Code 2,
statt zu warten.

```bash
pilldrops login --api-url http://localhost:8080 --key "$(cat /var/lib/sandboxd/bootstrap.key)"
```

Standardserver ist `http://localhost:8080`, wo der Quick Start der Engine einen
startet. `--api-url` oder `PILLDROPS_API_URL` / `PILLDROPS_API_KEY` überschreiben
den gespeicherten Login, der in `~/.sandforge/config.json` liegt.

## Verwendung

```bash
pilldrops sandbox create --template python-3.11
pilldrops exec <id> -- python3 -c 'print(6*7)'
pilldrops connect <id>                       # a real PTY: editors, REPLs, installers
pilldrops start <id> --port 8000 -- python3 -m http.server 8000
pilldrops sandbox open <id>                  # the preview in a browser
pilldrops sandbox pause <id> && pilldrops sandbox resume <id>
pilldrops sandbox rm <id> --confirm
```

`pilldrops --help` listet alle Befehle auf. Mit `--json` ist die Ausgabe
maschinenlesbar, die Exit-Codes sind stabil (0 ok, 1 Fehler, 2 falsche
Verwendung, 3 nicht authentifiziert, und `exec` endet mit dem Code des
entfernten Befehls), und nichts fragt nach, außer stdin ist ein Terminal, sodass
Skripte und Agents die CLI gefahrlos aufrufen können. `pilldrops ai` gibt einen
Guide für KI-Agenten aus.

## Die Shell

`pilldrops shell`, oder einfach `pilldrops` im Terminal, öffnet einen
`pilldrops> `-Prompt, der jeden Befehl von hier ausführt und dich bei Bedarf
zuerst anmeldet. Anführungszeichen und Backslashes funktionieren wie in einer
POSIX-Shell, aber nichts wird expandiert. `help` listet die Befehle auf; `exit`,
`quit` oder Ctrl-D beenden sie. Ctrl-C stoppt den laufenden Befehl oder verwirft
die Zeile am Prompt, und ein fehlschlagender Befehl gibt nur seinen Fehler aus.
Jeder Befehl läuft in einem eigenen Prozess, also kehrt `connect` mit dem
Terminal im alten Zustand zum Prompt zurück. Sie ist für Menschen gedacht: Skripte
und Agents sollten Befehle direkt ausführen. `pilldrops shell <id>` bedeutet
weiterhin `connect <id>`.

## Alles Weitere, was die API bietet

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

`pilldrops api` erreicht jede `/v1`-Route ohne eigenen Befehl, mit dem
gespeicherten Zugang und denselben Exit-Codes:

```bash
pilldrops api GET /v1/whoami
pilldrops api PATCH /v1/projects/<id> --data '{"name":"renamed"}'
echo '{"cap_usd":5}' | pilldrops api PATCH /v1/sandboxes/<id>/agent/budget --data -
```

`/v1/members` und `/v1/orgs` lehnen API-Keys absichtlich ab; nutze dafür das
Dashboard.

## Für KI-Agenten (MCP)

```bash
claude mcp add pilldrops -- pilldrops mcp
```

`pilldrops mcp` stellt die Plattform als MCP-Tools über stdio bereit und nutzt
dabei den gespeicherten Login. `pkg/mcp` ist derselbe Server als Bibliothek, mit
einem HTTP-Transport für Server, die ihn einbinden wollen.

## Was die CLI mitsendet

Jede Anfrage trägt `User-Agent: pilldrops-cli/<version> (<os>/<arch>)`. Wenn ein
Coding-Agent die CLI ausführt, kommt ` agent/<name>` dazu (zum Beispiel
`agent/claude-code`), und `sandbox create` wird als `cli-agent` markiert. So
kann der Dienst die Läufe eines Agenten von Ihren unterscheiden. Der Agent wird
aus `AI_AGENT` oder `AGENT` gelesen, danach aus den Variablen, die Claude Code,
Cursor, Gemini CLI und Codex setzen. Mit `AI_AGENT=0` wird kein Agentenname
gesendet. Weitere Angaben zu Ihrem Rechner kommen nicht hinzu.

## Aufbau

- `cmd/pilldrops` — die CLI. Ihre Version steht in `internal/cli/version.go`;
  halte sie im Einklang mit `pkg/mcp.ServerVersion`.
- `pkg/mcp` — der MCP-Server.
- `npm/` — das Paket `@pilldrops/cli`, ein Launcher, der das Binary herunterlädt.

Releases: Tagge `vX.Y.Z`, und der Release-Workflow baut die vier Binaries und
eine `SHA256SUMS`.

## Lizenz

[MIT](LICENSE).
