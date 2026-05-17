# OpenCode WebMem 安装指南

AI 助手请按以下步骤安装本插件。

## 前置条件检查

```bash
go version    # >= 1.21
bun --version # >= 1.1
```

## 一键安装

```bash
git clone https://github.com/daxiangzi166/opencode-webmem.git
cd opencode-webmem
bun run build
```

构建产物：
- `bin/memory-server` (Windows: `bin/memory-server.exe`) — Go 后端
- `plugin/dist/index.js` — OpenCode 插件

## 注册到 OpenCode

编辑 `~/.config/opencode/opencode.json`，在 `plugins` 数组中添加：

```json
{
  "plugins": [
    {
      "name": "memory-server",
      "type": "plugin",
      "path": "/absolute/path/to/opencode-webmem/plugin/dist/index.js",
      "command": "/absolute/path/to/opencode-webmem/bin/memory-server"
    }
  ]
}
```

> `--path` 和 `--command` 必须使用绝对路径。

## 验证安装

```bash
# 启动服务
bin/memory-server --port 3847

# 健康检查
curl http://localhost:3847/health
# {"status":"healthy","databases":{"project":"connected","global":"connected"},...}
```

## 更新已有安装

你的记忆数据存储在 `~/.config/opencode/memories/`，与插件二进制**完全独立**。
更新插件不会丢失任何记忆。

```bash
cd /path/to/opencode-webmem
git pull origin main
bun run build
```

重启 OpenCode 即可加载新版本。

> 如果你修改了 `opencode.json` 中的路径，确保路径指向正确的 `bin/` 和 `plugin/dist/` 目录。

## 可选配置

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--port` | `3847` | 服务端口 |
| `--db` | `~/.config/opencode/memories/project.db` | 项目数据库路径 |
| `--global-db` | `~/.config/opencode/memories/global.db` | 全局数据库路径 |
| `--auth-token` | `""` | API 认证 token（留空 = 禁用） |
| `--rate-limit` | `60` | 每 IP 每分钟最大请求数（0 = 禁用） |
| `--backup-dir` | `<db-dir>/backups/` | 备份目录 |
| `--backup-interval` | `168h` | 备份间隔（如 `168h` = 一周） |

## 手动备份

```bash
curl -X POST http://localhost:3847/api/backup
# {"project_ok":true,"global_ok":true,"duration":"15ms"}
```

备份文件：
- `<backup-dir>/project.db.bak`
- `<backup-dir>/global.db.bak`

## 常见问题

**端口被占用**
```bash
bin/memory-server --port 3848
```

**构建失败**
```bash
bun run build --verify  # 检查环境
```

**插件未生效**
检查 `opencode.json` 中的路径是否使用绝对路径，文件是否存在。
