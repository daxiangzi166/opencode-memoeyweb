# OpenCode Memory Plugin

A persistent memory system for OpenCode with SQLite storage and a Web UI.

## Features

| Feature | Description |
|---------|-------------|
| Persistence | SQLite-backed storage (project + global scopes) |
| Web UI | Dark/Light theme, bilingual (EN/ZH), tag filtering |
| Export | Single or bulk memory export as Markdown |
| Plugin | Integrates with OpenCode's memory tool |

## Tools

- `memory_save` — Save a memory with tags and scope
- `memory_search` — Search memories by content and tags
- `memory_delete` — Delete a memory by ID
- `memory_list` — List memories with optional scope/tag filters

## Quick Start

### Prerequisites

- Go 1.21+
- Node.js 18+ (for plugin)

### Install

```bash
git clone <repo-url>
cd opencode-memoeyweb
make build
```

### Configure

Add to your `~/.config/opencode/opencode.json`:

```json
{
  "plugins": [
    {
      "name": "memory-server",
      "type": "plugin",
      "path": "path/to/plugin/dist/index.js",
      "command": "path/to/bin/memory-server.exe"
    }
  ]
}
```

Run the server manually:

```bash
bin/memory-server.exe
```

Open http://localhost:3847

## Architecture

```mermaid
graph TD
    A[OpenCode CLI] --> B[Plugin TS]
    B --> C[Memory Server Go]
    C --> D[(SQLite Project)]
    C --> E[(SQLite Global)]
    C --> F[Web UI]
    F --> C
```

## Project Structure

```
opencode-memoeyweb/
├── backend/           Go backend (Gin + SQLite)
│   ├── main.go
│   ├── handlers/      HTTP handlers
│   └── storage/       SQLite storage layer
├── web/               Web UI
│   ├── index.html
│   ├── style.css
│   ├── app.js
│   └── locales/       Translation files
├── plugin/            OpenCode plugin (TypeScript)
│   └── src/index.ts
├── docs/              Screenshots and docs
├── bin/               Build output
├── Makefile           Build script
└── opencode.json      Plugin config template
```

## Configuration

| Setting | Default | Description |
|---------|---------|-------------|
| `--port` | `3847` | Server port |
| `--static` | `web` | Static files directory |
| `--db` | `~/.config/opencode/memories/project.db` | Project DB path |
| `--global-db` | `~/.config/opencode/memories/global.db` | Global DB path |

## License

MIT
