[English](README.md) • 中文

# OpenCode 持久化记忆插件

基于 SQLite 的持久化记忆系统，提供 Web UI 可视化管理。

## 功能特性

| 特性 | 描述 |
|------|------|
| 持久化 | SQLite 存储，支持项目/全局两种范围 |
| Web UI | 暗色/亮色主题切换，中英文双语，标签过滤 |
| 导出 | 单条或批量导出为 Markdown |
| 插件 | 集成至 OpenCode 记忆工具链 |

## 工具

- `memory_save` — 保存记忆（支持标签和范围）
- `memory_search` — 搜索记忆（按内容和标签）
- `memory_delete` — 删除记忆
- `memory_list` — 列出记忆（支持范围/标签过滤）

## 快速开始

### 前置条件

- Go 1.21+
- Node.js 18+（用于插件编译）

### 安装

```bash
git clone <repo-url>
cd opencode-memoeyweb
make build
```

### 配置

在 `~/.config/opencode/opencode.json` 中注册：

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

手动启动服务：

```bash
bin/memory-server.exe
```

打开 http://localhost:3847

## 架构

```mermaid
graph TD
    A[OpenCode CLI] --> B[插件 TypeScript]
    B --> C[记忆服务 Go]
    C --> D[(SQLite 项目)]
    C --> E[(SQLite 全局)]
    C --> F[Web UI]
    F --> C
```

## 项目结构

```
opencode-memoeyweb/
├── backend/           Go 后端 (Gin + SQLite)
│   ├── main.go
│   ├── handlers/      HTTP 处理器
│   └── storage/       SQLite 存储层
├── web/               Web UI
│   ├── index.html
│   ├── style.css
│   ├── app.js
│   └── locales/       翻译文件
├── plugin/            OpenCode 插件 (TypeScript)
│   └── src/index.ts
├── docs/              截图和文档
├── bin/               构建输出
├── Makefile           构建脚本
└── opencode.json      插件配置模板
```

## 配置参数

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--port` | `3847` | 服务端口 |
| `--static` | `web` | 静态文件目录 |
| `--db` | `~/.config/opencode/memories/project.db` | 项目数据库路径 |
| `--global-db` | `~/.config/opencode/memories/global.db` | 全局数据库路径 |

## 许可证

MIT
