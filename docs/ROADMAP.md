# menwik: hoja de ruta por hitos

> Documento vivo. Al terminar cada sesión de trabajo, marca las tareas completadas (`[x]`), actualiza **Estado actual** y añade una entrada al **Registro de sesiones**.

## Estado actual

- **Hito en curso:** ninguno. H0–H9 están implementados y la v0.1.0 está publicada en <https://github.com/MrAxf/menwik>. Quedan comprobaciones manuales.
- **Siguiente tarea:** comprobaciones manuales pendientes: `menwik sync github` con una wiki real (enlaces, imágenes de `assets/`, `_Sidebar.md`, y los avisos sin credenciales y con la wiki sin inicializar), un agente configurado solo con `setup` (H4), el recorrido de H5 con el teclado y H6 en Windows Terminal (sixel) y WezTerm (iTerm2). Antes de usar el binario nuevo con el `.menwik` del proyecto, recompilar `bin/menwik.exe` y reiniciar el MCP: las migraciones 3 y 4 hacen que un binario anterior ya no pueda abrir la base.
- **Bloqueos:** ninguno

## Objetivo

Los agentes de código pierden el contexto del proyecto entre sesiones y, cuando varios trabajan sobre un mismo objetivo, no tienen dónde dejar lo que han descubierto o decidido. **menwik** es un binario Go único que guarda, por proyecto, en `.menwik/`:

1. una **wiki** en Markdown con la documentación del proyecto, indexada con SQLite FTS5, y
2. una **memoria compartida** (notas agrupadas por objetivos) que se puede consultar y navegar desde la misma wiki.

Se accede a ella desde una **TUI** (ecosistema Charm) pensada para personas y desde un **servidor MCP** (stdio) pensado para agentes. Puede importar y exportar Markdown e imágenes, sincronizarse con una carpeta y con la wiki de GitHub del repositorio.

## Decisiones tomadas

| Tema | Decisión |
|---|---|
| Fuente de verdad | **SQLite** (`.menwik/menwik.db`). Los `.md` solo existen al exportar o sincronizar |
| Driver SQLite | `modernc.org/sqlite` v1.64.0, driver `"sqlite"` (Go puro, sin CGO; DSN con `_busy_timeout`, `_journal_mode=WAL`, `_foreign_keys=on`; FTS5 incluido, comprobado en H1; `_txlock=immediate` para que los escritores esperen en `busy_timeout`) |
| Concurrencia | WAL + `busy_timeout` + **control optimista por versión** (`expected_version` al escribir). No hay locks |
| Memoria | Notas (`fact`, `decision`, `progress`, `question`) con agente, etiquetas y un objetivo opcional; cada objetivo tiene un estado. No hay reparto de tareas ni claims |
| Conflictos con GitHub | El merge es el de `sync <dir>` (`textdiff.Merge3` con `sync_state`), no el de git, que solo transporta. La página en conflicto guarda los marcadores (`menwik` / `github`), queda con `conflict=1` y se resuelve editándola; mientras tanto no se publica, pero el resto sí |
| Formato de la wiki de GitHub | `a/b` ↔ `a-b.md` (numerado si está ocupado), `home` ↔ `Home.md`. La primera línea es un comentario HTML invisible, `<!-- menwik {json} -->`, con slug, título, etiquetas y los enlaces cuyo slug no se deduce. Los `[[links]]` se publican como enlaces Markdown con la URL completa, porque el orden de `[[a\|b]]` en GitHub es ambiguo; al leer se aceptan todas las formas. Un `_Sidebar.md` ajeno no se toca |
| Clon de la wiki | Caché desechable que se iguala al remoto en cada sync, siempre con `--git-dir` explícito para no tocar el repo del proyecto. Las bases de lo publicado se guardan después del push. Si se reescribió el historial remoto, se sincroniza como la primera vez y no se borra nada |
| Agentes que se configuran | Claude Code, Codex CLI, Gemini CLI, Copilot CLI y VS Code |
| Módulo | `github.com/MrAxf/menwik` (Go 1.27) |
| CLI | `cobra` (`github.com/spf13/cobra` v1.10.2) |
| TUI | Bubble Tea v2 + Bubbles + Lip Gloss + Glamour, todos bajo `charm.land/`: `bubbletea/v2` v2.4.1, `bubbles/v2` v2.2.2, `lipgloss/v2` v2.1.1, `glamour/v2` v2.1.0 (versiones a 2026-12-20) |
| MCP | SDK oficial `github.com/modelcontextprotocol/go-sdk` v1.9.1 (paquete `.../mcp`: `NewServer`, `AddTool`, `StdioTransport`, `NewInMemoryTransports`), transporte stdio |
| GitHub | Uso del CLI `git` mediante `os/exec`, así se aprovechan las credenciales que ya tiene el usuario. No se usa go-git ni la API REST, porque la wiki de GitHub no tiene API |
| Build y CI | `Taskfile.yml` (`build`, `test`, `lint`); versión inyectada con `-ldflags -X .../internal/buildinfo.*`. CI con `actions/checkout@v6`, `setup-go@v6`, `golangci-lint-action@v9` (golangci-lint v2.16, la v2.13 no admite Go 1.27; config `version: "2"`) |
| Rutas de `setup` (verificadas dic. 2026) | Claude: `.mcp.json` / `~/.claude.json` (`mcpServers`, `type: stdio`) + `CLAUDE.md` / `~/.claude/CLAUDE.md`. Codex: `.codex/config.toml` (solo en proyectos de confianza) / `~/.codex/config.toml` (`[mcp_servers.menwik]`) + `AGENTS.md` / `~/.codex/AGENTS.md`. Gemini: `.gemini/settings.json` / `~/.gemini/settings.json` (`mcpServers`, sin `type`) + `GEMINI.md` / `~/.gemini/GEMINI.md`. Copilot CLI: `.github/mcp.json` / `~/.copilot/mcp-config.json` o `$COPILOT_HOME` (`mcpServers`, `type: local`, `tools: ["*"]`) + `.github/copilot-instructions.md` / `~/.copilot/copilot-instructions.md`. VS Code: `.vscode/mcp.json` / `<UserConfigDir>/Code/User/mcp.json` (`servers`, `type: stdio`) + `.github/copilot-instructions.md` (sin instrucciones de usuario). Se registra `menwik mcp` sin ruta: `menwik` tiene que estar en el PATH |
| Identidad MCP | `MENWIK_AGENT` tiene prioridad; si no está, `clientInfo.name` del handshake; si tampoco, `mcp` |
| Imágenes en la TUI | Soporte nativo de Bubble Tea v2.4 (`tea.View.Images`): detecta el protocolo (consulta kitty, XTVERSION, DA1 para sixel, `TERM`/`TERM_PROGRAM`, tmux y screen), codifica en kitty (placeholders Unicode), iTerm2, sixel o half-blocks y borra el gráfico cuando la imagen sale de la vista. `--image-protocol` o `$MENWIK_IMAGE_PROTOCOL` lo fuerzan con `tea.WithImageProtocol`. En Axfterm (`TERM_PROGRAM=axfterm`, fuera de tmux y screen) se usa kitty: responde a la consulta kitty pero no da su nombre, así que Bubble Tea elegiría sixel, que Axfterm 0.15 dibuja mal. No hay paquete `termimg` propio. Se decodifican PNG, JPEG, GIF y WebP (`golang.org/x/image/webp`) |
| Carpeta de Markdown | `a/b` ↔ `a/b.md` con front matter `title` y `tags` (`go.yaml.in/yaml/v4` v4.0.0; las demás claves se conservan en el archivo, no en la base). Ruta → slug sin acentos (`golang.org/x/text`). Lectura y escritura con `os.Root`, sin salir de la carpeta |
| Merge | Propio, por líneas (`internal/textdiff`, compartido con el diff de `setup`), con marcadores `menwik` / `folder`. Con conflicto, los marcadores van solo a la página y el archivo no se toca hasta resolverla. Sin base común, toda diferencia es conflicto |
| Borrados en `sync` | Se propagan si el otro lado no cambió; si cambió, gana la edición. Una carpeta vacía o ausente que ya se había sincronizado es un error, para no borrar la wiki |
| `import` sobre páginas existentes | Si alguna tiene otro contenido no se importa nada, salvo con `--overwrite` o `--skip` |
| Publicación | goreleaser v2 (`.goreleaser.yaml`): windows, linux y darwin en amd64 y arm64, sin CGO; `zip` en Windows y `tar.gz` en el resto. `release.yml` publica al subir una etiqueta `v*` (`goreleaser-action@v7`). La versión lleva `v`, igual que con `go install` |
| Licencia | MIT |
| Idioma | El código, la CLI y la TUI en inglés; la documentación en el idioma que se quiera (el README, en inglés) |

## Alcance

### Sí entra
- `menwik init`: crea `.menwik/` (base de datos, `config.toml`, `.gitignore` para `cache/`) y detecta la wiki de GitHub a partir de `origin`.
- `menwik setup`: registra el MCP y añade instrucciones a cada agente. Es idempotente, admite `--remove` y `--agents` y `--scope project|user`.
- Wiki: páginas con slug jerárquico (`arch/storage`), título, etiquetas, enlaces `[[slug]]` con backlinks, imágenes guardadas como assets (BLOB en la base de datos) e historial de revisiones (las últimas N por página, solo como red de seguridad).
- Memoria: objetivos y notas, con búsqueda FTS. En la wiki aparece una sección virtual **Memory** con una página de solo lectura por objetivo y la búsqueda es unificada.
- Búsqueda FTS5 con bm25 y snippets, usando el tokenizador `unicode61 remove_diacritics 2`.
- MCP: herramientas de wiki, memoria y assets. La identidad del agente sale de `clientInfo.name` del MCP o de `MENWIK_AGENT`.
- TUI: navegar, ver Markdown renderizado, buscar, crear, editar (textarea interno o `$EDITOR`), renombrar y borrar páginas; ver y añadir memoria; ver conflictos.
- Imágenes en la TUI: protocolos kitty, iTerm2 y sixel si el terminal los soporta, con half-blocks como alternativa. Se muestran en un **visor modal**.
- Import y export de carpetas de Markdown con imágenes y front matter YAML. Sincronización bidireccional con una carpeta local y con `<repo>.wiki.git`.
- `menwik reindex` y `menwik search` desde la CLI.

### No entra (para evitar sobreingeniería)
- Embeddings o búsqueda vectorial.
- Servidor MCP por HTTP o SSE, autenticación o modo multiusuario remoto.
- Interfaz web y editor WYSIWYG.
- Edición colaborativa en tiempo real.
- Imágenes inline dentro del scroll del Markdown (solo modal).
- Asignación de tareas, locks o colas entre agentes.
- Daemon o sincronización automática en segundo plano: la sincronización siempre se lanza a mano.
- Otros backends (GitLab, Confluence, Notion) y render de Mermaid o diagramas.
- Interfaz para navegar el historial de revisiones (solo `menwik page restore` en la CLI si sobra tiempo).
- Borrar páginas desde el MCP: los agentes no borran.
- Importar memoria desde GitHub: la memoria se exporta en un solo sentido.

Si durante el desarrollo aparece algo que no está en **Sí entra**, se anota en **Ideas aparcadas** en lugar de implementarlo.

## Arquitectura

```
cmd/menwik/main.go          # cobra root; sin argumentos abre la TUI
internal/project/           # localizar .menwik subiendo desde cwd, config.toml
internal/store/             # sqlite, migraciones, pages, revisions, links, tags, assets, goals, memories, search
internal/markdown/          # front matter, parseo de [[links]] y ![](img), reescritura de rutas
internal/mcpserver/         # registro de tools sobre store
internal/agents/            # un adaptador por agente (claude, codex, gemini, copilot, vscode)
internal/sync/              # carpeta (export, import, sync) y github (clon en .menwik/cache)
internal/textdiff/          # diff y merge a tres bandas por líneas
internal/tui/               # modelos Bubble Tea por pantalla (las imágenes, con tea.View.Images)
```

Contenido de `.menwik/`: `menwik.db`, `config.toml`, `.gitignore` y `cache/` (clon de la wiki de GitHub y caché de imágenes; no se versiona).

### Esquema (resumen)
- `pages(id, slug UNIQUE, title, content, version, conflict, created_at, updated_at, updated_by)`
- `page_revisions(page_id, version, content, updated_at, updated_by)`, con poda a N revisiones.
- `pages.tags`: copia de `page_tags` separada por espacios (migración 4), solo para que la lea el índice FTS.
- `page_tags(page_id, tag)` y `links(from_page_id, to_slug)`
- `assets(id, name UNIQUE, mime, sha256, data BLOB, created_at)`
- `goals(id, slug UNIQUE, title, description, status[open|done|abandoned], created_by, timestamps)`
- `memories(id, goal_id NULL, type, content, tags, agent, created_at, superseded_by NULL)`; `tags` separadas por espacios.
- `pages_fts(title, content, tags)` y `memories_fts(content, tags)`: FTS5 con *external content* y triggers.
- Páginas virtuales de solo lectura: `memory` (índice de objetivos y notas sin objetivo) y `memory/<goal>`; el prefijo `memory` está reservado.
- `sync_state(target, key, base_hash, base_content)`: base del merge a tres bandas para la sincronización de carpeta y de GitHub.

### Herramientas MCP
`wiki_search(query, prefix, tags, limit)`, `wiki_read` (devuelve el contenido, la versión y los primeros `backlinks_limit` backlinks), `wiki_list(prefix, limit, offset)`, `wiki_write(slug, title, content, tags, expected_version)`, `memory_add`, `memory_search`, `goal_create`, `goal_list`, `goal_get` (el objetivo con sus notas), `goal_set_status` y `asset_get` (devuelve ImageContent). Las instrucciones del servidor explican el flujo: buscar antes de escribir, registrar decisiones como memoria y documentar lo estable en la wiki.

---

## Hitos y tareas

### H0: Bootstrap
- [x] `git init`, `go mod init`, estructura de carpetas, `cobra` con el comando raíz y `version`.
- [x] Comprobar las versiones estables y los import paths de Bubble Tea v2, go-sdk de MCP y modernc sqlite (con Context7).
- [x] Makefile o Taskfile mínimo (`build`, `test`, `lint`) y CI en GitHub Actions (`go test` y `golangci-lint` en linux y windows).

**Criterio de cierre:** `menwik version` funciona en Windows y Linux.

### H1: Núcleo de almacenamiento y `init`
- [x] `project`: localizar `.menwik` subiendo desde cwd, más el flag `--project`; leer y escribir `config.toml`.
- [x] `store`: abrir la base con WAL, `busy_timeout`, `foreign_keys` y migraciones versionadas (`user_version`).
- [x] CRUD de páginas con versión optimista, revisiones con poda, etiquetas y extracción de enlaces al guardar.
- [x] FTS5 de páginas con triggers, búsqueda con bm25 y `snippet()`, y `reindex`.
- [x] Assets: alta por bytes o ruta, deduplicación por sha256 y lectura.
- [x] `menwik init` (con detección de la wiki de GitHub desde `.git/config`), `menwik search` y `menwik reindex`.
- [x] Tests de tabla para store, sobre todo de concurrencia: dos escritores con la misma `expected_version` → uno falla.

**Criterio de cierre:** `menwik init` crea `.menwik/` y `menwik search` encuentra páginas creadas desde los tests.

### H2: Memoria integrada
- [x] Tablas de objetivos y notas, FTS de notas, `superseded_by` para marcar notas obsoletas.
- [x] Búsqueda unificada (páginas y notas, con el tipo de resultado indicado).
- [x] Páginas virtuales `memory/<goal>`, renderizadas desde la base al leerlas y de solo lectura, con enlaces `[[memory/<goal>]]` utilizables desde la wiki.
- [x] Subcomandos de la CLI `menwik goal ...` y `menwik mem add/search` (útiles para scripts y pruebas).

**Criterio de cierre:** una nota añadida con `menwik mem add` aparece en `menwik search` y en la página `memory/<goal>`.

### H3: Servidor MCP
- [x] `menwik mcp` con stdio y la lista de herramientas de arriba, con esquemas tipados.
- [x] Identidad del agente (clientInfo o env) guardada en `updated_by` y `agent`.
- [x] Errores claros ante un conflicto de versión, devolviendo el contenido actual para que el agente reintente.
- [x] Test de integración con el cliente del SDK sobre transporte en memoria.

**Criterio de cierre:** un agente real (Claude Code) lee y escribe páginas y memoria mediante el MCP.

### H4: `menwik setup` para agentes
- [x] Interfaz `Agent{Detect, Install, Remove}` y un adaptador por agente. **Antes de implementar cada adaptador, verificar en su documentación el formato y la ruta de configuración:**
  - Claude Code: `.mcp.json` (proyecto) o `~/.claude.json` (usuario), más una sección en `CLAUDE.md`.
  - Codex CLI: `config.toml` (`[mcp_servers.menwik]`), más `AGENTS.md`.
  - Gemini CLI: `.gemini/settings.json` (`mcpServers`), más `GEMINI.md`.
  - Copilot CLI: su `mcp-config.json`, más `.github/copilot-instructions.md`.
  - VS Code: `.vscode/mcp.json` (`servers`), más `.github/copilot-instructions.md`.
- [x] Editar los archivos de instrucciones de forma idempotente, entre marcadores `<!-- menwik:start --> … <!-- menwik:end -->`. Al tocar JSON y TOML, conservar las claves que ya existen.
- [x] `--dry-run` muestra el diff. Tests con golden files.

**Criterio de cierre:** ejecutar `setup` dos veces seguidas no cambia nada la segunda vez, y `--remove` deja los archivos como estaban.

### H5: TUI básica
- [x] Shell de la aplicación con un layout de dos paneles: árbol de páginas, con la sección Memory, y vista Glamour. Barra de estado y ayuda con `bubbles/help`.
- [x] Búsqueda incremental (FTS) con saltos al resultado.
- [x] Editor con `textarea` y `e` para abrir `$EDITOR` mediante `tea.ExecProcess`. Al guardar se usa la versión optimista y, si hay conflicto, se avisa.
- [x] Crear, renombrar (actualizando los `[[links]]` entrantes) y borrar con confirmación.
- [x] Pantalla de memoria: objetivos, notas, cambio de estado y alta de notas.
- [x] Navegación por `[[links]]` y backlinks.
- [x] Recarga cuando otro proceso escribe, sondeando `PRAGMA data_version` cada 2 s.
- [x] Indicador y filtro de páginas en conflicto.

**Criterio de cierre:** desde la TUI se puede gestionar la wiki completa sin usar la CLI.

### H6: Imágenes en la TUI
- [x] Detectar el protocolo, con la opción `--image-protocol` para forzarlo. Lo hace Bubble Tea v2.4 (ver **Decisiones tomadas**).
- [x] Codificadores kitty, iTerm2 y sixel, más half-block como alternativa. Evaluado: los trae Bubble Tea v2.4, así que no se usa `rasterm` ni se implementan.
- [x] En el visor, las imágenes aparecen como marcadores `[img: nombre]` seleccionables; `enter` abre un modal que dibuja la imagen escalada y limpia el gráfico al cerrarse.
- [x] Añadir imágenes a una página desde la TUI (ruta de archivo → asset → inserta `![](assets/nombre)`).

**Criterio de cierre:** la imagen se ve en kitty o WezTerm, en Windows Terminal (sixel) y, con half-block, en un terminal sin soporte gráfico.

### H7: Import, export y sincronización con una carpeta
- [x] `markdown`: front matter (`title`, `tags`), conversión entre ruta y slug, y reescritura de rutas de imágenes en los dos sentidos (relativas ↔ `assets/<nombre>`).
- [x] `menwik export <dir>`: páginas como `.md`, imágenes en `assets/` y memoria en `memory/<goal>.md` (solo lectura).
- [x] `menwik import <dir>`: crea o actualiza páginas e importa las imágenes referenciadas. `--overwrite`/`--skip`.
- [x] `menwik sync <dir>`: bidireccional usando `sync_state` como base; si los dos lados cambiaron, merge a tres bandas (diff3) y, si hay conflicto, se guardan los marcadores y `conflict=1`.
- [x] Tests con carpetas temporales para los escenarios: solo local, solo base de datos, ambos, borrado en un lado.

**Criterio de cierre:** exportar y volver a importar (`export` → `import`) deja el mismo contenido.

### H8: Sincronización con la wiki de GitHub
- [x] Resolver la URL (`config.toml` o `origin` → `https://github.com/o/r.wiki.git`) y mantener un clon en `.menwik/cache/github-wiki`.
- [x] Correspondencia de nombres: slug `a/b` ↔ `a-b.md` (la wiki de GitHub es plana), guardando el slug original en un comentario o front matter; `Home.md` ↔ `home`; `_Sidebar.md` generado.
- [x] Flujo `menwik sync github`: igualar el clon al remoto, sincronizar en los dos sentidos (los conflictos se marcan), commit y `push` de lo que no está en conflicto; si alguien publicó entre medias, se repite.
- [x] La memoria se publica en un solo sentido como `Memory-<goal>.md`.
- [x] Mensajes claros si la wiki no está inicializada en GitHub (hay que crear la primera página desde la web) o si no hay credenciales.
- [x] Tests contra un repositorio bare local que simula el remoto.

**Criterio de cierre:** un cambio hecho en la web de GitHub y otro hecho en local acaban sincronizados en los dos lados.

### H9: Pulido y publicación
- [x] README, `menwik --help` completo y un ejemplo de flujo multiagente.
- [x] Dogfooding: documentar menwik en su propio `.menwik`.
- [x] Configuración de goreleaser (binarios para windows, linux y darwin) e instalación con `go install`.

---

## Verificación de punta a punta
1. `go test ./...`, que incluye los tests de store, MCP en memoria, setup con golden files, sincronización de carpetas y GitHub con un remoto bare.
2. En un repositorio de prueba: `menwik init` → `menwik setup --agents claude` → abrir Claude Code y comprobar que `wiki_write` y `memory_add` funcionan → `menwik` (TUI) muestra la página y la nota.
3. Concurrencia: lanzar dos `menwik mcp` en paralelo (dos agentes) escribiendo la misma página; uno recibe un conflicto de versión y la TUI refleja el cambio sin reiniciarse.
4. Imágenes: `menwik import` de una carpeta con PNG y abrir el visor en kitty o WezTerm, Windows Terminal (sixel) y un terminal sin soporte (half-block).
5. GitHub: `menwik sync github` contra una wiki real de prueba, editar en la web, volver a sincronizar y provocar un conflicto para comprobar que aparecen los marcadores y el indicador en la TUI.

---

## Ideas aparcadas
_(Lo que surja fuera de alcance se anota aquí para decidir más adelante.)_

- Borrar una página borra también sus revisiones (`ON DELETE CASCADE`). Si se quiere poder recuperar páginas borradas, habría que conservarlas aparte.
- Slugs solo ASCII (`[a-z0-9._-]` por segmento). Valorar transliterar acentos (`decisión` → `decision`) al normalizar.
- Editar o borrar notas de memoria (hoy solo se añaden y se marcan como superseded), y borrar o renombrar objetivos.
- Objetivos jerárquicos (`memory/a/b`): hoy el slug de un objetivo es un solo segmento.
- El ranking de la búsqueda unificada mezcla bm25 de dos tablas FTS distintas, que no son del todo comparables. Si molesta, normalizar o intercalar resultados.
- Una base creada antes de H2 con páginas reales bajo `memory/…` quedaría tapada por las virtuales; no se migra porque no hay bases así.
- `setup --remove --agents vscode` quita el bloque de `.github/copilot-instructions.md` aunque Copilot CLI siga configurado (el archivo es compartido). Habría que contar qué agentes lo usan.
- Copilot CLI también lee `CLAUDE.md`, `AGENTS.md` y `GEMINI.md`, así que puede ver la sección de menwik repetida.
- JSONC (comentarios o comas finales) en `.vscode/mcp.json` y otros: hoy `setup` se niega a editarlo y pide hacerlo a mano.
- `setup --dry-run` imprime líneas de contexto de los archivos de configuración, que pueden contener tokens (p. ej. cabeceras `Authorization` en `~/.claude.json`). Valorar ocultar valores sensibles en el diff.
- Si un archivo de configuración era `{}` antes de `setup`, `--remove` lo borra en vez de dejar `{}`.
- TUI: en el editor y en los diálogos `ctrl+c` no sale (se sale con `esc` y después `q`); no se pueden escribir tabuladores en el `textarea` porque `tab` cambia de campo.
- TUI: el estilo `dark` de Glamour muestra los `##` de los encabezados; valorar un estilo propio.
- TUI: los `[[links]]` se ven como código inline con `↗`; no se pueden seguir con el ratón ni seleccionar dentro del texto (se usa el selector `l`).
- Axfterm 0.15: sixel sale mal (una franja con la parte de abajo de la imagen y la pantalla desplazada) e iTerm2 no dibuja nada. Es un problema de Axfterm, no de menwik; si se arregla, se puede quitar la excepción de `tui.DetectImageProtocol`.
- `axf terminal send --text` llega como pegado (bracketed paste), así que no sirve para pulsar letras en pruebas automáticas de la TUI.
- `--dry-run` en `import` y `sync` para ver los cambios antes de aplicarlos.
- Al importar, convertir los enlaces relativos `[texto](otra.md)` en `[[slug]]`; hoy se dejan como están.
- `sync` no borra de la carpeta las imágenes que ya no usa ninguna página.
- La wiki de GitHub: solo se leen los `.md` (no `.markdown`, `.textile`…), y los enlaces a una página cuyo archivo se renombra en la web no se reescriben en las demás hasta que se editan.
- `sync github` con `origin` por SSH usa la URL HTTPS; quien no tenga credenciales HTTPS debe poner `wiki_url` a mano. Valorar deducir la URL SSH.
- Publicar en Homebrew, Scoop o Winget, firmar los binarios e imagen Docker.
- Decidir si se versiona `.menwik/menwik.db`: `init` solo ignora `cache/`, pero la base es binaria, git no la puede fusionar y contiene la memoria. También los archivos `-wal` y `-shm`, que hoy no se ignoran.

## Registro de sesiones
| Fecha | Hito | Hecho | Pendiente / notas |
|---|---|---|---|
| 2026-12-20 | — | Planificación inicial y creación de esta hoja de ruta | Empezar por H0 |
| 2026-12-20 | H0 | Repo git, módulo, `cobra` con raíz y `version` (+ `--version`), `internal/buildinfo`, test, Taskfile, `.golangci.yml`, CI linux/windows. `menwik version` probado en Windows y Linux (WSL) | Sin commit ni remoto aún, el CI no se ha ejecutado. `task` y `golangci-lint` no están instalados en local |
| 2026-12-20 | H1 | `internal/project` (Find/Init, `config.toml` con BurntSushi/toml, detección de la wiki de GitHub desde `.git/config` incl. worktrees), `internal/markdown.ExtractLinks`, `internal/store` (WAL + `_txlock=immediate`, migraciones por `user_version`, páginas con versión optimista y `ConflictError`, revisiones con poda, tags, links/backlinks, FTS5 con bm25 y snippet, `Reindex`, assets con dedupe sha256), comandos `init`, `search`, `reindex` y flag `--project`. Tests de concurrencia (2 stores, 16 escritores) | Reintento ante `SQLITE_BUSY` al migrar una base nueva (el paso a WAL no respeta `busy_timeout`). Añadido el preset `std-error-handling` a `.golangci.yml`; `golangci-lint` sigue sin probarse en local |
| 2026-12-20 | H2 | Migración 2 (`goals`, `memories` con `superseded_by`, `memories_fts(content, tags)` con triggers), `store` de objetivos y notas (`CreateGoal`, `ListGoals`, `SetGoalStatus`, `AddMemory` con `Supersedes`, `SearchMemories` con filtros), búsqueda unificada con `Kind` (`Search` = `SearchPages` + `SearchMemories`), páginas virtuales `memory` y `memory/<goal>` de solo lectura (`ErrReadOnly`, incluidas en `ListPages`, enlazables con backlinks), `Reindex` también de notas. CLI: `goal create/list/show/status`, `mem add/search` (`--agent`, por defecto `$MENWIK_AGENT` o `cli`; `-` lee de stdin), `search` muestra el tipo. Criterio de cierre probado en test y a mano | Notas superseded fuera de la búsqueda salvo `--all`. Ideas aparcadas: editar/borrar notas, objetivos jerárquicos, ranking mixto |
| 2026-12-20 | H3 | `go-sdk` v1.9.1. `internal/mcpserver`: 11 herramientas con `mcp.AddTool` y structs tipados (`json` snake_case + `jsonschema`), `ReadOnlyHint` en las de lectura, instrucciones del servidor con el flujo. Identidad del agente en `updated_by`/`agent`/`created_by`. Conflicto de versión → resultado `isError` con versión esperada/actual, autor y contenido actual completo; pistas en errores de slug existente, solo lectura y no encontrado. `asset_get` devuelve `ImageContent` (o `EmbeddedResource` si no es imagen). `menwik mcp` (stdio). Tests con `NewInMemoryTransports` y prueba de humo por stdio con el binario | Criterio de cierre (Claude Code real) pendiente de prueba manual |
| 2026-12-20 | H4 | Commit de H3. `internal/agents`: interfaz `Agent` (+ `Noter`), adaptadores claude/codex/gemini/copilot/vscode con scope project/user y `Detect` por binario en PATH o directorio de config, overlay `Files` (los agentes que comparten archivo componen sus cambios; `Apply` borra directorios que quedan vacíos), bloque Markdown entre marcadores (respeta CRLF), edición JSON por empalme de bytes (conserva orden, indentación y formato; solo se reescribe si cambia la entrada), edición textual de la tabla TOML `[mcp_servers.menwik]` validada con BurntSushi/toml, diff unificado propio. `menwik setup [--agents] [--scope] [--remove] [--dry-run]`; sin `--agents` usa los detectados; en scope user no exige proyecto. Golden files (11 casos) que comprueban también idempotencia y que `--remove` restaura byte a byte; `.gitattributes` con `-text` para testdata. Probado a mano en un repo de prueba | Prueba con Claude Code real pendiente (cierra H3). Ideas aparcadas: bloque compartido de Copilot, instrucciones repetidas en Copilot CLI, JSONC, secretos en el diff, `{}` borrado |
| 2026-12-20 | H9 (parcial) | Limpieza de menwik: quitados los archivos de `menwik setup` de la raíz y el `.menwik` de prueba (copia en el scratchpad de la sesión). `.menwik` recreado con `init` y una wiki de 10 páginas (`inicio`, `arq/*`, `uso/*`, `dev/desarrollo`, `proyecto/*`). Memoria con 6 objetivos abiertos (H3–H9) y sus notas pendientes. `.mcp.json` con ruta absoluta al binario | Recargar los MCP de Claude Code (`/mcp` o reinicio) para que `menwik` conecte. Las páginas y notas se escribieron con la API del store, porque el MCP no estaba conectado |
| 2026-12-20 | H5 | Charm v2 (`bubbletea` v2.4.1, `bubbles` v2.2.2, `lipgloss` v2.1.1, `glamour` v2.1.0). Store: `RenamePage` (reescribe los `[[links]]` entrantes como nueva versión con revisión; el título por defecto sigue al slug), `SetConflict`, guardar limpia `conflict`, `Watcher` con `PRAGMA data_version` sobre una conexión fija. `markdown.ReplaceLinks`/`RewriteLinks` (respetan código). `internal/tui`: árbol jerárquico con carpetas sintéticas y sección Memory, visor Glamour (dark/light según `BackgroundColorMsg`) con cabecera y backlinks, búsqueda incremental con debounce de 150 ms, editor `textarea` (`i`) y `$EDITOR` (`e`, `ctrl+e` desde el editor) con diálogo de conflicto (sobrescribir / descartar y recargar / seguir), crear/renombrar/borrar con confirmación, selector de enlaces y backlinks con historial (`backspace`), pantalla de memoria (objetivos, estado, alta de notas y objetivos), recarga cada 2 s, filtro e indicador de conflictos, ayuda con `bubbles/help`. `menwik` sin argumentos abre la TUI (autor `$MENWIK_AGENT` o `tui`). Tests del modelo sin terminal. Arrancada en un terminal real: render, navegación, recarga ante `menwik mem add` y salida | Recorrido manual completo con teclado pendiente (las letras no se pueden enviar con `axf`). Ideas aparcadas: `ctrl+c` en editor, tabuladores, estilo de encabezados, enlaces en el texto |
| 2026-12-21 | H6 | Bubble Tea v2.4.1 ya trae imágenes (`View.Images`, detección, kitty/iTerm2/sixel/half-blocks): se usa en lugar de un `termimg` propio. `markdown`: `ExtractImages`, `ReplaceImages`, `AssetName` (`assets/<nombre>`, también `./` y `/`, URL-decoded), `AssetRef` (escapa espacios y paréntesis) y el helper común `replaceOutsideCode` para enlaces e imágenes. TUI: marcadores `▣ img: nombre` en el visor; `o` abre el modal (o un selector si hay varias) que ocupa el cuerpo, con nombre, píxeles, MIME, tamaño y protocolo, `←/→` para pasar de imagen y errores dentro del modal (no es asset, no existe, no se decodifica); `a` en el visor añade una imagen al final de la página (reintenta sobre la versión nueva si otro escribió entre medias) y `ctrl+o` en el editor la inserta en el cursor; nombres ocupados por otra imagen → `nombre-2.ext`; la misma imagen reutiliza su asset. `--image-protocol auto\|kitty\|iterm2\|sixel\|halfblocks` (o `$MENWIK_IMAGE_PROTOCOL`). Tests de markdown, del modal, del alta y del flag | Prueba de punta a punta en Axfterm 0.15 (teclas reales con `axf` y SendKeys, capturas de pantalla): kitty y half-blocks bien (proporción, transparencia, cambio de imagen, sin restos al cerrar, alta con `a`); sixel roto (solo se ve una franja con la parte de abajo de la imagen, en el borde inferior, y desaparecen la barra de estado y la ayuda) e iTerm2 no dibuja nada. Por eso en Axfterm se fuerza kitty (`tui.DetectImageProtocol`). Pendiente: Windows Terminal y WezTerm |
| 2026-12-22 | H7 | Commit de H6. `internal/textdiff` (diff sacado de `agents`, `Merge3`, `Merge2`), front matter en `markdown` (`ParseDoc`/`RenderDoc`), migración 3 (`sync_state`), `PageInput.Conflict`, `DeletePageVersion`, `internal/sync` y los comandos `export`, `import [--overwrite\|--skip]` y `sync <dir>`. La memoria se escribe en un solo sentido. Las imágenes con el mismo nombre y otro contenido se numeran, y nunca se pisa un archivo ni una página que cambió durante la sincronización. Tests de cada escenario y prueba con una copia de la wiki del proyecto: `export` → `import` → `export` da carpetas idénticas | `bin/menwik.exe` sin recompilar (lo usa el MCP). `sync github` responde que aún no está disponible |
| 2026-12-22 | H8 | Commit de H7. `internal/sync`: interfaz `layout` (carpeta y wiki), `wiki.go` (nombres planos, comentario de metadatos, enlaces, `_Sidebar.md`), `git.go` y `github.go` (clon en `.menwik/cache/github-wiki`, reintento del push, bloqueo, historial reescrito, mensajes de error), bases diferidas hasta el push, y `menwik sync github`. Tests contra un remoto bare: los dos lados, borrados, conflictos, push rechazado y fallido, colisiones de nombres, memoria y sidebar. Prueba con el binario y una copia de la wiki del proyecto | Falta la prueba con una wiki real de GitHub. `bin/menwik.exe` sin recompilar |
| 2026-12-22 | H9 | Commit de H8. Ayuda de la CLI por grupos, con ejemplos y variables de entorno (`help_test.go` valida que los comandos y flags de los ejemplos existen). `README.md` en inglés con un ejemplo de dos agentes, `LICENSE` (MIT), `.goreleaser.yaml`, `release.yml` y la tarea `snapshot`. Los ejemplos del README, probados con la CLI y con dos `menwik mcp` a la vez. `goreleaser check` y un snapshot en una copia del repo: los 6 paquetes, sus checksums y `version` en Windows, bien. `go install ./cmd/menwik` también. Claude Code ha leído y escrito páginas de la wiki por el MCP, con lo que se cumple el criterio de cierre de H3 | Al cerrar la implementación, sin remoto, no se habían podido probar `release.yml` ni `go install ...@latest`. `bin/menwik.exe` sin recompilar |
| 2026-12-22 | Publicación | Repositorio público `MrAxf/menwik` (solo `main`) y v0.1.0 con los 6 paquetes. Historial reescrito con el autor MrAxf (noreply). CI en verde en linux y windows tras subir golangci-lint a v2.16 y fijar LF en los `.go`. Probados `go install ...@latest` y los binarios de Releases en Windows y Linux (WSL) | Las comprobaciones manuales de **Siguiente tarea** |
| 2026-12-23 | Wikis grandes | Mejoras tras usar menwik con una wiki de 5.960 páginas: las etiquetas entran en el índice (migración 4), `wiki_search` y `menwik search` filtran por prefijo y etiquetas (con filtro, la consulta puede ir vacía), y `wiki_search`, `wiki_list` y `wiki_read` acotan sus listas y avisan si falta algo (`more`, `total`, `backlinks_total`). Tests de filtros, migración desde el esquema 3 y topes. Probado con una copia de esa wiki: migra en 1,4 s | Sin commit ni versión nueva. golangci-lint no está instalado aquí, solo `go vet` y `gofmt` |
