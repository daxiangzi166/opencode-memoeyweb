# AGENTS.md

OpenCode 持久化记忆插件 — SQLite 存储 + Web UI 可视化管理。

## 技术栈

- **后端**: Go (mattn/go-sqlite3, gin-gonic/gin)
- **前端**: Vanilla HTML/CSS/JS (无构建步骤)
- **插件**: TypeScript (OpenCode Plugin SDK)
- **存储**: SQLite (项目记忆 + 全局记忆)

## 构建命令

```bash
build.bat              # 一键构建 Go 后端 + 打包插件
cd backend && go build -o ../bin/memory-server.exe   # 仅构建后端
```

## Web UI 设计风格

模仿 OpenCode 官网的科技风:
- 深色背景 (#0a0a0a / #111)
- 白色/浅灰文字 (#e5e5e5)
- 琥珀色点缀 (#d4a574 / #c9a87c)
- 细微边框 (rgba(255,255,255,0.06))
- 无衬线字体 (Inter) + 等宽字体 (JetBrains Mono)
- 半透明容器 + 平滑过渡动画

## 项目结构

```
backend/        Go 后端 (REST API + SQLite + 静态文件服务)
web/            Web UI 静态文件 (由 Go 后端提供)
plugin/         OpenCode 插件 (TypeScript)
bin/            构建输出目录
```

## 关键端口

- Go 后端: localhost:3847
- Web UI: http://localhost:3847/

## 替换 opencode-mem

完成后从 `~/.config/opencode/opencode.json` 的 plugin 列表移除 `opencode-mem`，注册本插件。
