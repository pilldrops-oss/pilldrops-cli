[English](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.md) · **Español** · [Português](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.pt-BR.md) · [Deutsch](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.de.md) · [Français](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.fr.md) · [日本語](https://github.com/pilldrops-oss/pilldrops-cli/blob/main/README.ja.md)

# CLI de pilldrops

La línea de comandos de [PillDrops](https://github.com/pilldrops-oss/pilldrops),
un motor autoalojado que ejecuta código no confiable en microVMs aisladas. Crea
sandboxes, ejecuta comandos, abre una shell real, mueve archivos, expón puertos
y controla todo desde un agente de IA por MCP.

## Instalación

```bash
npm install -g @pilldrops/cli       # fetches the binary for your platform
# or download pilldrops_<os>_<arch> from the latest release:
curl -fsSL -o pilldrops https://github.com/pilldrops-oss/pilldrops-cli/releases/latest/download/pilldrops_linux_amd64
chmod +x pilldrops
# or build it:
go install github.com/pilldrops-oss/pilldrops-cli/cmd/pilldrops@latest
```

macOS, Linux y Windows, amd64 y arm64 (`pilldrops_windows_amd64.exe`). En macOS y Linux, `pilldrops upgrade` reemplaza el binario por
la última versión.

## Apúntalo a tu servidor

```bash
pilldrops login                              # asks for the server and the key
pilldrops whoami
```

En una terminal, `login` te pide la URL del servidor, te dice dónde generar una
clave (`<server>/dashboard`, API keys), lee la clave sin mostrarla, la valida con
el servidor y solo la guarda si es aceptada; una clave rechazada sale con código 3
y no guarda nada. Para scripts, o donde no haya terminal, pasa la clave tú mismo:
ahí `login` sin `--key` sale con código 2 en lugar de esperar.

```bash
pilldrops login --api-url http://localhost:8080 --key "$(cat /var/lib/sandboxd/bootstrap.key)"
```

El servidor por defecto es `http://localhost:8080`, donde el inicio rápido del
motor levanta uno. `--api-url` o `PILLDROPS_API_URL` / `PILLDROPS_API_KEY`
tienen prioridad sobre el login guardado, que vive en `~/.sandforge/config.json`.

## Úsalo

```bash
pilldrops sandbox create --template python-3.11
pilldrops exec <id> -- python3 -c 'print(6*7)'
pilldrops connect <id>                       # a real PTY: editors, REPLs, installers
pilldrops start <id> --port 8000 -- python3 -m http.server 8000
pilldrops sandbox open <id>                  # the preview in a browser
pilldrops sandbox pause <id> && pilldrops sandbox resume <id>
pilldrops sandbox rm <id> --confirm
```

`pilldrops --help` lista todos los comandos. La salida es legible por máquinas con
`--json`, los códigos de salida son estables (0 ok, 1 error, 2 uso incorrecto, 3 no
autenticado, y `exec` sale con el código del comando remoto), y nada pide
confirmación salvo que stdin sea una terminal, así que scripts y agentes pueden
llamarla con seguridad. `pilldrops ai` imprime una guía escrita para agentes de IA.

## La shell

`pilldrops shell`, o `pilldrops` a secas en una terminal, abre un prompt
`pilldrops> ` que ejecuta todos los comandos de aquí, iniciando sesión primero si
hace falta. Las comillas y las barras invertidas funcionan como en una shell POSIX,
aunque no se expande nada. `help` lista los comandos; `exit`, `quit` o Ctrl-D
salen. Ctrl-C detiene el comando en curso, o descarta la línea en el prompt, y un
comando que falla solo imprime su error. Cada comando corre en su propio proceso,
así que `connect` vuelve al prompt con la terminal como estaba. Está pensada para
personas: scripts y agentes deberían ejecutar los comandos directamente.
`pilldrops shell <id>` sigue significando `connect <id>`.

## Todo lo demás que ofrece la API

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

`pilldrops api` llega a cualquier ruta `/v1` sin un verbo tipado, con la
credencial guardada y los mismos códigos de salida:

```bash
pilldrops api GET /v1/whoami
pilldrops api PATCH /v1/projects/<id> --data '{"name":"renamed"}'
echo '{"cap_usd":5}' | pilldrops api PATCH /v1/sandboxes/<id>/agent/budget --data -
```

`/v1/members` y `/v1/orgs` rechazan las API keys a propósito; usa el panel para
esas.

## Para agentes de IA (MCP)

```bash
claude mcp add pilldrops -- pilldrops mcp
```

`pilldrops mcp` sirve la plataforma como herramientas MCP por stdio usando el
login guardado. `pkg/mcp` es el mismo servidor como biblioteca, con un transporte
HTTP para un servidor que quiera montarlo.

## Qué envía la CLI

Cada petición lleva `User-Agent: pilldrops-cli/<version> (<os>/<arch>)`. Cuando
un agente de programación ejecuta la CLI, añade ` agent/<name>` (por ejemplo
`agent/claude-code`) y `sandbox create` se marca como `cli-agent`, para que el
servicio distinga las ejecuciones de un agente de las tuyas. El agente se lee
de `AI_AGENT` o `AGENT` y, si no, de las variables que definen Claude Code,
Cursor, Gemini CLI y Codex. Con `AI_AGENT=0` no se envía ningún nombre de
agente. No se añade ningún otro dato de tu equipo.

## Estructura

- `cmd/pilldrops` — la CLI. Su versión está en `internal/cli/version.go`; mantenla
  sincronizada con `pkg/mcp.ServerVersion`.
- `pkg/mcp` — el servidor MCP.
- `npm/` — el paquete `@pilldrops/cli`, un lanzador que descarga el binario.

Versiones: crea la etiqueta `vX.Y.Z` y el workflow de release compila los cuatro
binarios y un `SHA256SUMS`.

## Licencia

[MIT](LICENSE).
