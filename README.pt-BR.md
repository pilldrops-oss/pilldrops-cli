[English](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.md) · [Español](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.es.md) · **Português** · [Deutsch](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.de.md) · [Français](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.fr.md) · [日本語](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.ja.md)

# CLI do pilldrops

A linha de comando do [PillDrops](https://github.com/pilldrops-oss/pilldrops),
um engine self-hosted que roda código não confiável em microVMs isoladas. Crie
sandboxes, rode comandos, abra um shell de verdade, mova arquivos, exponha portas
e controle tudo a partir de um agente de IA via MCP.

## Instalação

```bash
npm install -g @pilldrops/cli       # fetches the binary for your platform
# or download pilldrops_<os>_<arch> from the latest release:
curl -fsSL -o pilldrops https://github.com/pilldrops-oss/pilldrops-cli/releases/latest/download/pilldrops_linux_amd64
chmod +x pilldrops
# or build it:
go install github.com/pilldrops-oss/pilldrops-cli/cmd/pilldrops@latest
```

macOS, Linux e Windows, amd64 e arm64 (`pilldrops_windows_amd64.exe`). No macOS e no Linux, `pilldrops upgrade` substitui o binário pela
versão mais recente.

## Aponte para o seu servidor

```bash
pilldrops login                              # asks for the server and the key
pilldrops whoami
```

Em um terminal, `login` pede a URL do servidor, diz onde criar uma chave
(`<server>/dashboard`, API keys), lê a chave sem exibi-la, valida com o servidor
e só a salva se for aceita; uma chave recusada sai com código 3 e não salva nada.
Para scripts, ou onde não houver terminal, passe a chave você mesmo: nesse caso
`login` sem `--key` sai com código 2 em vez de esperar.

```bash
pilldrops login --api-url http://localhost:8080 --key "$(cat /var/lib/sandboxd/bootstrap.key)"
```

O servidor padrão é `http://localhost:8080`, onde o quick start do engine sobe
um. `--api-url` ou `PILLDROPS_API_URL` / `PILLDROPS_API_KEY` têm prioridade sobre
o login salvo, que fica em `~/.sandforge/config.json`.

## Como usar

```bash
pilldrops sandbox create --template python-3.11
pilldrops exec <id> -- python3 -c 'print(6*7)'
pilldrops connect <id>                       # a real PTY: editors, REPLs, installers
pilldrops start <id> --port 8000 -- python3 -m http.server 8000
pilldrops sandbox open <id>                  # the preview in a browser
pilldrops sandbox pause <id> && pilldrops sandbox resume <id>
pilldrops sandbox rm <id> --confirm
```

`pilldrops --help` lista todos os comandos. A saída é legível por máquina com
`--json`, os códigos de saída são estáveis (0 ok, 1 erro, 2 uso incorreto, 3 não
autenticado, e `exec` sai com o código do comando remoto), e nada pede
confirmação a menos que o stdin seja um terminal, então scripts e agentes podem
chamá-la com segurança. `pilldrops ai` imprime um guia escrito para agentes de IA.

## O shell

`pilldrops shell`, ou só `pilldrops` em um terminal, abre um prompt `pilldrops> `
que roda todos os comandos daqui, fazendo login antes se precisar. Aspas e barras
invertidas funcionam como em um shell POSIX, mas nada é expandido. `help` lista
os comandos; `exit`, `quit` ou Ctrl-D saem. Ctrl-C para o comando em execução, ou
descarta a linha no prompt, e um comando que falha só imprime o erro. Cada
comando roda no próprio processo, então `connect` volta ao prompt com o terminal
como estava. Ele é feito para pessoas: scripts e agentes devem rodar os comandos
diretamente. `pilldrops shell <id>` continua significando `connect <id>`.

## Tudo o mais que a API oferece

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

`pilldrops api` acessa qualquer rota `/v1` sem um verbo tipado, com a credencial
salva e os mesmos códigos de saída:

```bash
pilldrops api GET /v1/whoami
pilldrops api PATCH /v1/projects/<id> --data '{"name":"renamed"}'
echo '{"cap_usd":5}' | pilldrops api PATCH /v1/sandboxes/<id>/agent/budget --data -
```

`/v1/members` e `/v1/orgs` recusam API keys de propósito; use o dashboard para
essas.

## Para agentes de IA (MCP)

```bash
claude mcp add pilldrops -- pilldrops mcp
```

`pilldrops mcp` expõe a plataforma como ferramentas MCP via stdio usando o login
salvo. `pkg/mcp` é o mesmo servidor como biblioteca, com um transporte HTTP para
um servidor que queira montá-lo.

## O que a CLI envia

Cada requisição leva `User-Agent: pilldrops-cli/<version> (<os>/<arch>)`. Quando
um agente de programação executa a CLI, ela acrescenta ` agent/<name>` (por
exemplo `agent/claude-code`) e `sandbox create` é marcado como `cli-agent`, para
que o serviço diferencie as execuções de um agente das suas. O agente é lido de
`AI_AGENT` ou `AGENT` e, se não houver, das variáveis que Claude Code, Cursor,
Gemini CLI e Codex definem. Com `AI_AGENT=0`, nenhum nome de agente é enviado.
Nenhum outro dado da sua máquina é acrescentado.

## Estrutura

- `cmd/pilldrops` — a CLI. A versão fica em `internal/cli/version.go`; mantenha-a
  em sincronia com `pkg/mcp.ServerVersion`.
- `pkg/mcp` — o servidor MCP.
- `npm/` — o pacote `@pilldrops/cli`, um launcher que baixa o binário.

Releases: crie a tag `vX.Y.Z` e o workflow de release compila os quatro binários
e um `SHA256SUMS`.

## Licença

[MIT](LICENSE).
