[English](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.md) · [Español](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.es.md) · [Português](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.pt-BR.md) · [Deutsch](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.de.md) · **Français** · [日本語](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.ja.md)

# CLI pilldrops

La ligne de commande de [PillDrops](https://github.com/pilldrops-oss/pilldrops),
un moteur auto-hébergé qui exécute du code non fiable dans des microVM isolées.
Créez des sandboxes, lancez des commandes, ouvrez un vrai shell, déplacez des
fichiers, exposez des ports et pilotez le tout depuis un agent IA via MCP.

## Installation

```bash
npm install -g @pilldrops/cli       # fetches the binary for your platform
# or download pilldrops_<os>_<arch> from the latest release:
curl -fsSL -o pilldrops https://github.com/pilldrops-oss/pilldrops-cli/releases/latest/download/pilldrops_linux_amd64
chmod +x pilldrops
# or build it:
go install github.com/pilldrops-oss/pilldrops-cli/cmd/pilldrops@latest
```

macOS, Linux et Windows, amd64 et arm64 (`pilldrops_windows_amd64.exe`). Sous macOS et Linux, `pilldrops upgrade` remplace le binaire par
la dernière version.

## Connectez-le à votre serveur

```bash
pilldrops login                              # asks for the server and the key
pilldrops whoami
```

Dans un terminal, `login` demande l’URL du serveur, vous indique où générer une
clé (`<server>/dashboard`, API keys), lit la clé sans l’afficher, la vérifie
auprès du serveur et ne l’enregistre que si elle est acceptée ; une clé refusée
sort avec le code 3 et n’enregistre rien. Pour les scripts, ou partout sans
terminal, passez la clé vous-même : `login` sans `--key` sort alors avec le
code 2 au lieu d’attendre.

```bash
pilldrops login --api-url http://localhost:8080 --key "$(cat /var/lib/sandboxd/bootstrap.key)"
```

Le serveur par défaut est `http://localhost:8080`, où le démarrage rapide du
moteur en lance un. `--api-url` ou `PILLDROPS_API_URL` / `PILLDROPS_API_KEY`
remplacent le login enregistré, stocké dans `~/.sandforge/config.json`.

## Utilisation

```bash
pilldrops sandbox create --template python-3.11
pilldrops exec <id> -- python3 -c 'print(6*7)'
pilldrops connect <id>                       # a real PTY: editors, REPLs, installers
pilldrops start <id> --port 8000 -- python3 -m http.server 8000
pilldrops sandbox open <id>                  # the preview in a browser
pilldrops sandbox pause <id> && pilldrops sandbox resume <id>
pilldrops sandbox rm <id> --confirm
```

`pilldrops --help` liste toutes les commandes. La sortie est lisible par une
machine avec `--json`, les codes de sortie sont stables (0 ok, 1 erreur,
2 mauvaise utilisation, 3 non authentifié, et `exec` sort avec le code de la
commande distante), et rien ne demande de confirmation sauf si stdin est un
terminal : scripts et agents peuvent donc l’appeler sans risque.
`pilldrops ai` affiche un guide écrit pour les agents IA.

## Le shell

`pilldrops shell`, ou `pilldrops` seul dans un terminal, ouvre une invite
`pilldrops> ` qui exécute toutes les commandes décrites ici, en vous connectant
d’abord si nécessaire. Les guillemets et les barres obliques inverses
fonctionnent comme dans un shell POSIX, mais rien n’est développé. `help` liste
les commandes ; `exit`, `quit` ou Ctrl-D en sortent. Ctrl-C arrête la commande en
cours, ou abandonne la ligne à l’invite, et une commande qui échoue affiche
simplement son erreur. Chaque commande tourne dans son propre processus, donc
`connect` revient à l’invite avec le terminal dans son état d’origine. Il est
conçu pour les humains : scripts et agents doivent lancer les commandes
directement. `pilldrops shell <id>` signifie toujours `connect <id>`.

## Tout ce que l’API propose d’autre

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

`pilldrops api` atteint n’importe quelle route `/v1` sans commande dédiée, avec
l’identifiant enregistré et les mêmes codes de sortie :

```bash
pilldrops api GET /v1/whoami
pilldrops api PATCH /v1/projects/<id> --data '{"name":"renamed"}'
echo '{"cap_usd":5}' | pilldrops api PATCH /v1/sandboxes/<id>/agent/budget --data -
```

`/v1/members` et `/v1/orgs` refusent volontairement les clés d’API ; utilisez le
tableau de bord pour celles-ci.

## Pour les agents IA (MCP)

```bash
claude mcp add pilldrops -- pilldrops mcp
```

`pilldrops mcp` expose la plateforme sous forme d’outils MCP via stdio, avec le
login enregistré. `pkg/mcp` est le même serveur sous forme de bibliothèque, avec
un transport HTTP pour un serveur qui souhaite l’intégrer.

## Ce que la CLI envoie

Chaque requête porte `User-Agent: pilldrops-cli/<version> (<os>/<arch>)`. Quand
un agent de code exécute la CLI, elle ajoute ` agent/<name>` (par exemple
`agent/claude-code`) et `sandbox create` est marqué `cli-agent`, pour que le
service distingue les exécutions d'un agent des vôtres. L'agent est lu dans
`AI_AGENT` ou `AGENT`, puis dans les variables que définissent Claude Code,
Cursor, Gemini CLI et Codex. Avec `AI_AGENT=0`, aucun nom d'agent n'est envoyé.
Aucune autre information sur votre machine n'est ajoutée.

## Organisation

- `cmd/pilldrops` — la CLI. Sa version se trouve dans `internal/cli/version.go` ;
  gardez-la alignée sur `pkg/mcp.ServerVersion`.
- `pkg/mcp` — le serveur MCP.
- `npm/` — le paquet `@pilldrops/cli`, un lanceur qui télécharge le binaire.

Versions : créez le tag `vX.Y.Z` et le workflow de release compile les quatre
binaires et un `SHA256SUMS`.

## Licence

[MIT](LICENSE).
