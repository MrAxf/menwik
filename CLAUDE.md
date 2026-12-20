# menwik

CLI/TUI y servidor MCP en Go que guarda la wiki y la memoria compartida de un proyecto para agentes de código (SQLite + FTS5, ecosistema Charm).

## Trabajo por sesiones

- La hoja de ruta, el alcance y las decisiones están en [docs/ROADMAP.md](docs/ROADMAP.md). **Léela al empezar cada sesión.**
- Trabaja sobre el hito indicado en **Estado actual**, en orden; no adelantes tareas de hitos posteriores.
- Respeta la sección **No entra**. Lo que quede fuera de alcance se anota en **Ideas aparcadas**, no se implementa.
- Al terminar la sesión: marca las tareas hechas con `[x]`, actualiza **Estado actual** y añade una fila al **Registro de sesiones**.
- Antes de usar una API de una librería (Bubble Tea, go-sdk de MCP, modernc sqlite…), consulta su documentación actual con Context7.

## Convenciones

- El código, los identificadores, la CLI y la TUI van en inglés.
- `go test ./...` tiene que pasar antes de cerrar una tarea.
