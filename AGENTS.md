# AGENTS.md

> 快速参考：`git clone <url> && cd opencode-webmem && bun run build`

OpenCode 持久化记忆插件 — SQLite 存储 + Web UI 可视化管理。

## 技术栈

- **后端**: Go (mattn/go-sqlite3, gin-gonic/gin)
- **前端**: Vanilla HTML/CSS/JS (无构建步骤)
- **插件**: TypeScript (OpenCode Plugin SDK)
- **存储**: SQLite (项目记忆 + 全局记忆)
- **备份**: SQLite VACUUM INTO 热备份，保留 2 份轮换

## 构建命令

```bash
bun run build              # 一键构建 Go 后端 + 打包插件
bun run build --go-only    # 仅构建 Go 后端
bun run build --plugin-only # 仅构建插件
bun run build --clean      # 清理构建产物
bun run build --verify     # 检查环境 + 构建产物
```

## 安装指南

详见 [INSTALL.md](INSTALL.md)。核心步骤：
1. 前置条件：Go >= 1.21, Bun >= 1.1
2. `bun run build`
3. 注册到 `~/.config/opencode/opencode.json`
4. `curl http://localhost:3847/health` 验证

## API 端点

| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/health` | 健康检查 |
| `POST` | `/api/backup` | 手动触发备份 |
| `POST` | `/api/memories` | 创建记忆 |
| `GET` | `/api/memories` | 列出记忆 |
| `GET` | `/api/memories/:id` | 获取记忆 |
| `PUT` | `/api/memories/:id` | 更新记忆 |
| `DELETE` | `/api/memories/:id` | 删除记忆 |
| `GET` | `/api/export/:id` | 导出单条记忆 |
| `GET` | `/api/export` | 导出全部记忆 |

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
backend/        Go 后端 (REST API + SQLite + 备份 + 中间件)
  errors/       统一错误处理
  middleware/   Rate limit, CORS, Recovery
  backup/       SQLite 热备份
web/            Web UI 静态文件 (由 Go 后端提供)
plugin/         OpenCode 插件 (TypeScript)
bin/            构建输出目录
```

## 关键端口

- Go 后端: localhost:3847
- Web UI: http://localhost:3847/

## 替换 opencode-mem

完成后从 `~/.config/opencode/opencode.json` 的 plugin 列表移除 `opencode-mem`，注册本插件。
