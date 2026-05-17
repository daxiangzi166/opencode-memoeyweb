import { type Plugin, tool } from "@opencode-ai/plugin"
import { spawn, type ChildProcess } from "child_process"
import path from "path"
import fs from "fs"
import net from "net"
import { fileURLToPath } from "url"

let serverProcess: ChildProcess | null = null
let serverStartPromise: Promise<void> | null = null
let currentPort = 3847
let serverUrl = "http://localhost:3847"
const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)

const LOGS_DIR = path.join(
  process.env.HOME || process.env.USERPROFILE || "",
  ".config", "opencode", "memories", "logs"
)
let logStream: fs.WriteStream | null = null

function logWrite(level: string, message: string) {
  const line = `[${new Date().toISOString()}] [${level}] ${message}\n`
  logStream?.write(line)
}

function rotateLogFiles() {
  try {
    fs.mkdirSync(LOGS_DIR, { recursive: true })
    const files = fs.readdirSync(LOGS_DIR)
      .filter(f => f.startsWith("server-") && f.endsWith(".log"))
      .sort()
    while (files.length >= 6) {
      const oldest = files.shift()!
      fs.unlinkSync(path.join(LOGS_DIR, oldest))
    }
  } catch (err) {
    logWrite("WARN", `rotateLogFiles error: ${err}`)
  }
}

function createLogFile(): string {
  rotateLogFiles()
  const ts = new Date().toISOString().replace(/[:.]/g, "-").slice(0, 19)
  const logFile = path.join(LOGS_DIR, `server-${ts}.log`)
  logStream = fs.createWriteStream(logFile, { flags: "a" })
  return logFile
}

async function findAvailablePort(): Promise<number> {
  for (let port = 3847; port <= 3857; port++) {
    try {
      await new Promise<void>((resolve, reject) => {
        const server = net.createServer()
        server.once("error", () => reject(new Error("in use")))
        server.once("listening", () => {
          server.close(() => resolve())
        })
        server.listen(port)
      })
      return port
    } catch {}
  }
  throw new Error("No available port in range 3847-3857")
}

async function ensureServer(context: { directory: string; worktree?: string }) {
  if (serverProcess) return
  if (serverStartPromise) return serverStartPromise

  serverStartPromise = (async () => {
    try {
      const res = await fetch(`${serverUrl}/api/health`)
      if (res.ok) return
    } catch {
      logWrite("INFO", "No existing server found, starting new instance")
    }

    const newPort = await findAvailablePort()
    currentPort = newPort
    serverUrl = `http://localhost:${currentPort}`

    const searchPaths = [
      path.join(__dirname, "..", "..", "bin", "memory-server.exe"),
      path.join(__dirname, "..", "..", "bin", "memory-server"),
      path.join(context.directory, "..", "bin", "memory-server.exe"),
      path.join(context.directory, "..", "bin", "memory-server"),
    ]
    let binaryPath = ""
    for (const p of searchPaths) {
      const resolved = path.resolve(p)
      if (fs.existsSync(resolved)) {
        binaryPath = resolved
        break
      }
    }
    if (!binaryPath) {
      throw new Error("memory-server binary not found. Run build.bat first.")
    }

    const homeDir = process.env.HOME || process.env.USERPROFILE || ""
    const projectDir = context.directory || homeDir
    const projectDB = path.join(projectDir, ".opencode", "memories", "project.db")
    const globalDB = path.join(homeDir, ".config", "opencode", "memories", "global.db")
    const staticDir = path.resolve(path.join(__dirname, "..", "..", "web"))
    try {
      fs.mkdirSync(path.dirname(projectDB), { recursive: true })
      fs.mkdirSync(path.dirname(globalDB), { recursive: true })
    } catch (err) {
      logWrite("WARN", `Failed to create db directories: ${err}`)
    }

    createLogFile()
    logWrite("INFO", `Starting memory server on :${currentPort}`)
    logWrite("INFO", `Binary: ${binaryPath}`)
    logWrite("INFO", `Web UI: ${serverUrl}`)

    serverProcess = spawn(binaryPath, [
      "--port", String(currentPort),
      "--db", projectDB,
      "--global-db", globalDB,
      "--static", staticDir,
    ], { stdio: "pipe" })

    serverProcess.stdout?.on("data", (data: Buffer) => {
      data.toString().split("\n").filter(Boolean).forEach(line => {
        logWrite("INFO", line.trim())
      })
    })
    serverProcess.stderr?.on("data", (data: Buffer) => {
      data.toString().split("\n").filter(Boolean).forEach(line => {
        logWrite("ERROR", line.trim())
      })
    })
    serverProcess.on("exit", (code: number | null) => {
      logWrite("WARN", `Server exited with code ${code}`)
      serverProcess = null
      serverStartPromise = null
    })

    const cleanup = () => {
      if (serverProcess) {
        serverProcess.kill()
        serverProcess = null
      }
      try { logStream?.end() } catch {}
      logStream = null
    }
    process.on("exit", cleanup)
    process.on("SIGTERM", cleanup)
    process.on("SIGINT", cleanup)

    let attempts = 0
    while (attempts < 20) {
      try {
        const res = await fetch(`${serverUrl}/api/health`)
        if (res.ok) {
          logWrite("INFO", "Server health check passed")
          return
        }
      } catch (err) {
        logWrite("DEBUG", `Health check attempt ${attempts + 1}: ${err}`)
      }
      await new Promise(r => setTimeout(r, 200))
      attempts++
    }
    throw new Error("memory-server failed to start health check")
  })()

  serverStartPromise = serverStartPromise!.catch((err: Error) => {
    logWrite("ERROR", `Server start failed: ${err.message}`)
    serverStartPromise = null
    throw err
  })

  return serverStartPromise
}

export const MemoryPlugin: Plugin = async (ctx) => {
  ensureServer(ctx).then(() => {
    const tui = (ctx.client as any)?.tui
    if (tui?.showToast) {
      tui.showToast({
        title: "Memory Plugin",
        message: `Web UI started at ${serverUrl}`,
        variant: "success",
        duration: 5000,
      }).catch(() => {})
    }
  }).catch((err: Error) => {
    const tui = (ctx.client as any)?.tui
    if (tui?.showToast) {
      tui.showToast({
        title: "Memory Plugin Error",
        message: `Failed to start: ${err.message}`,
        variant: "error",
        duration: 5000,
      }).catch(() => {})
    }
  })

  return {
    tool: {
      memory_save: tool({
        description: "Save a memory with content, tags, and scope (project or global)",
        args: {
          content: tool.schema.string().describe("Memory content text"),
          tags: tool.schema.array(tool.schema.string()).optional().describe("Tags for categorization"),
          scope: tool.schema.enum(["project", "global"]).optional().describe("Scope: project or global (default: project)"),
        },
        async execute(args, context) {
          await ensureServer(context)
          const res = await fetch(`${serverUrl}/api/memories`, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              content: args.content,
              tags: args.tags || [],
              scope: args.scope || "project",
              project_path: context.directory || "",
            }),
          })
          if (!res.ok) {
            const err = await res.json()
            throw new Error(err.error || "Failed to save memory")
          }
          return "Memory saved successfully"
        },
      }),

      memory_search: tool({
        description: "Search memories by query text and optional tag filters",
        args: {
          query: tool.schema.string().describe("Search query text"),
          scope: tool.schema.enum(["project", "global"]).optional().describe("Scope filter"),
          tags: tool.schema.array(tool.schema.string()).optional().describe("Filter by tags"),
          limit: tool.schema.number().optional().describe("Max results (default: 10)"),
        },
        async execute(args) {
          const params = new URLSearchParams()
          if (args.query) params.set("search", args.query)
          if (args.scope) params.set("scope", args.scope)
          if (args.tags) args.tags.forEach(t => params.append("tags", t))
          params.set("limit", String(args.limit || 10))
          const res = await fetch(`${serverUrl}/api/memories?${params}`)
          if (!res.ok) throw new Error("Failed to search memories")
          const data = await res.json()
          const memories = data.data || []
          if (memories.length === 0) return "No memories found"
          return memories.map((m: any) =>
            `[${m.id.slice(0, 8)}] ${m.scope} | ${m.tags || "no tags"}\n${m.content.slice(0, 200)}${m.content.length > 200 ? "..." : ""}`
          ).join("\n---\n")
        },
      }),

      memory_list: tool({
        description: "List all memories with optional scope and tag filters",
        args: {
          scope: tool.schema.enum(["project", "global", "all"]).optional().describe("Scope filter (default: project)"),
          tags: tool.schema.array(tool.schema.string()).optional().describe("Filter by tags"),
          limit: tool.schema.number().optional().describe("Max results (default: 20)"),
        },
        async execute(args) {
          const params = new URLSearchParams()
          params.set("scope", args.scope || "project")
          if (args.tags) args.tags.forEach(t => params.append("tags", t))
          params.set("limit", String(args.limit || 20))
          const res = await fetch(`${serverUrl}/api/memories?${params}`)
          if (!res.ok) throw new Error("Failed to list memories")
          const data = await res.json()
          const memories = data.data || []
          const total = data.total || 0
          if (memories.length === 0) return "No memories found"
          const summary = `Total: ${total} memories\n\n`
          return summary + memories.map((m: any) =>
            `[${m.id.slice(0, 8)}] ${m.scope} | ${m.tags || "no tags"}\n${m.content.slice(0, 200)}${m.content.length > 200 ? "..." : ""}`
          ).join("\n---\n")
        },
      }),

      memory_update: tool({
        description: "Update an existing memory by ID",
        args: {
          id: tool.schema.string().describe("Memory ID to update"),
          content: tool.schema.string().optional().describe("New content"),
          tags: tool.schema.array(tool.schema.string()).optional().describe("New tags"),
          scope: tool.schema.enum(["project", "global"]).optional().describe("New scope"),
        },
        async execute(args) {
          const res = await fetch(`${serverUrl}/api/memories/${args.id}`, {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              content: args.content,
              tags: args.tags,
              scope: args.scope,
            }),
          })
          if (!res.ok) {
            const err = await res.json()
            throw new Error(err.error || "Failed to update memory")
          }
          return `Memory ${args.id.slice(0, 8)} updated successfully`
        },
      }),

      memory_delete: tool({
        description: "Delete a memory by ID",
        args: {
          id: tool.schema.string().describe("Memory ID to delete"),
        },
        async execute(args) {
          const res = await fetch(`${serverUrl}/api/memories/${args.id}`, { method: "DELETE" })
          if (!res.ok) throw new Error("Failed to delete memory")
          return `Memory ${args.id.slice(0, 8)} deleted successfully`
        },
      }),
    },
  }
}

export default MemoryPlugin
