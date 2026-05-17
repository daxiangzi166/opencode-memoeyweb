#!/usr/bin/env bun
/**
 * OpenCode WebMem — 统一构建脚本
 *
 * 前置要求: Bun >= 1.1, Go >= 1.21
 *
 * 用法:
 *   bun run build            完整构建
 *   bun run build --ci       CI 模式（静默输出、严格检查）
 *   bun run build --verify   仅验证工具链，不构建
 *   bun run build --go-only  仅构建 Go 后端
 *   bun run build --plugin-only 仅构建插件 TS
 *   bun run build --clean    清理构建产物
 *   bun run build --help     显示帮助
 */

import { spawnSync } from "bun"
import { existsSync, mkdirSync, rmSync, statSync } from "fs"
import { resolve } from "path"
import { argv, exit, platform } from "process"

// ——— 常量 ———
const ROOT = import.meta.dir
const BIN_DIR = resolve(ROOT, "bin")
const PLUGIN_DIR = resolve(ROOT, "plugin")
const PLUGIN_DIST = resolve(PLUGIN_DIR, "dist")
const GO_MAIN = resolve(ROOT, "backend")
const GO_BIN_NAME = platform === "win32" ? "memory-server.exe" : "memory-server"
const GO_BIN = resolve(BIN_DIR, GO_BIN_NAME)
const PLUGIN_OUT = resolve(PLUGIN_DIST, "index.js")
const MIN_BUN = [1, 1, 0]
const MIN_GO = [1, 21, 0]

// ——— 工具函数 ———
const isWin = platform === "win32"

interface SpawnResult {
  success: boolean
  stdout: string
  stderr: string
  code: number
}

function run(
  cmd: string,
  args: string[],
  opts?: { cwd?: string; quiet?: boolean },
): SpawnResult {
  const result = spawnSync([cmd, ...args], {
    cwd: opts?.cwd ?? ROOT,
    stdio: ["ignore", "pipe", "pipe"],
  })
  const stdout = result.stdout?.toString() ?? ""
  const stderr = result.stderr?.toString() ?? ""
  const success = result.exitCode === 0

  if (!opts?.quiet) {
    if (stdout) process.stdout.write(stdout)
    if (stderr) process.stderr.write(stderr)
  }

  return { success, stdout, stderr, code: result.exitCode ?? -1 }
}

function fmtVersion(v: number[]): string {
  return v.join(".")
}

function parseVersion(s: string): number[] {
  return s.replace(/^v/, "").split(".").map((n) => {
    const i = parseInt(n, 10)
    return isNaN(i) ? 0 : i
  })
}

function versionGTE(current: number[], min: number[]): boolean {
  for (let i = 0; i < 3; i++) {
    const a = current[i] ?? 0
    const b = min[i] ?? 0
    if (a > b) return true
    if (a < b) return false
  }
  return true
}

function log(...msg: string[]) {
  console.log(`[build]`, ...msg)
}

function warn(...msg: string[]) {
  console.warn(`[warn]`, ...msg)
}

function error(...msg: string[]) {
  console.error(`[ERROR]`, ...msg)
}

function die(...msg: string[]) {
  error(...msg)
  exit(1)
}

// ——— 版本检查 ———
function checkBunVersion(): void {
  const v = parseVersion(Bun.version)
  log(`Bun version: ${Bun.version}`)
  if (!versionGTE(v, MIN_BUN)) {
    die(
      `Bun >= ${fmtVersion(MIN_BUN)} required (found ${Bun.version})`,
      `Upgrade: ${isWin ? "powershell -c \"irm bun.sh/install.ps1 | iex\"" : "curl -fsSL https://bun.sh/install | bash"}`,
    )
  }
}

function checkGoVersion(): string {
  const r = run("go", ["version"], { quiet: true })
  if (!r.success) die("Go not found in PATH. Install Go >= " + fmtVersion(MIN_GO))
  const match = r.stdout.match(/go(\d+\.\d+\.?\d*)/)
  if (!match) die("Cannot parse Go version from: " + r.stdout.trim())
  const v = parseVersion(match[1])
  log("Go version: " + r.stdout.trim())
  if (!versionGTE(v, MIN_GO)) {
    die(`Go >= ${fmtVersion(MIN_GO)} required (found ${match[1]})`)
  }
  return match[1]
}

// ——— 清理 ———
function removeDir(path: string, label: string): void {
  if (!existsSync(path)) return
  for (let attempt = 1; attempt <= 3; attempt++) {
    try {
      rmSync(path, { recursive: true, force: true })
      log(`  Removed: ${label}/`)
      return
    } catch (e: any) {
      if (attempt === 3) {
        die(
          `Cannot remove ${path}: ${e.message}`,
          "Close other programs using files in this directory and retry.",
        )
      }
      warn(`Retry ${attempt}/3: ${e.message}`)
    }
  }
}

function clean(): void {
  log("Cleaning build artifacts...")
  removeDir(BIN_DIR, "bin")
  removeDir(PLUGIN_DIST, "plugin/dist")
  log("Clean complete.")
}

// ——— Go 构建 ———
function buildGo(): void {
  log("Building Go backend...")
  if (!existsSync(BIN_DIR)) mkdirSync(BIN_DIR, { recursive: true })

  const ver = spawnSync(["git", "describe", "--tags", "--always"], { cwd: ROOT, stdio: ["ignore", "pipe", "pipe"] })
  const version = ver.stdout?.toString().trim() || "dev"
  const sha = spawnSync(["git", "rev-parse", "--short", "HEAD"], { cwd: ROOT, stdio: ["ignore", "pipe", "pipe"] })
  const commit = sha.stdout?.toString().trim() || "unknown"

  const ldflags = `-s -w -X main.Version=${version} -X main.GitCommit=${commit}`

  const result = run("go", [
    "build",
    `-ldflags=${ldflags}`,
    "-o", GO_BIN,
    ".",
  ], { cwd: GO_MAIN })

  if (!result.success) die("Go build failed")
  if (!existsSync(GO_BIN)) die(`Go binary not found at: ${GO_BIN}`)
  const size = statSync(GO_BIN).size
  log(`  Output: ${GO_BIN} (${(size / 1024).toFixed(1)} KB)`)
}

// ——— 插件构建 ———
function buildPlugin(): void {
  log("Installing plugin dependencies...")
  const installResult = run("bun", ["install"], { cwd: PLUGIN_DIR })
  if (!installResult.success) die("bun install failed in plugin/")

  log("Compiling TypeScript plugin...")
  const buildResult = run("bun", [
    "build",
    "src/index.ts",
    "--outdir", "dist",
    "--target", "node",
    "--format", "esm",
  ], { cwd: PLUGIN_DIR })

  if (!buildResult.success) die("Plugin build failed")
  if (!existsSync(PLUGIN_OUT)) die(`Plugin output not found at: ${PLUGIN_OUT}`)
  const size = statSync(PLUGIN_OUT).size
  log(`  Output: ${PLUGIN_OUT} (${(size / 1024).toFixed(1)} KB)`)
}

// ——— 验证 ———
function verifyOnly(): void {
  log("=== Verification Mode ===")
  log("")
  checkBunVersion()
  checkGoVersion()

  const goBinExists = existsSync(GO_BIN)
  const pluginOutExists = existsSync(PLUGIN_OUT)

  log("")
  log("Build artifacts:")
  log(`  Go binary:     ${goBinExists ? "OK" : "NOT FOUND"}  ${GO_BIN}`)
  log(`  Plugin output: ${pluginOutExists ? "OK" : "NOT FOUND"}  ${PLUGIN_OUT}`)

  if (!goBinExists || !pluginOutExists) {
    warn("Some artifacts missing. Run without --verify to build.")
  }
  log("")
  log("Verification complete.")
}

// ——— 主流程 ———
function usage(): void {
  console.log(`
Usage: bun run build [options]

Options:
  --help           Show this help message
  --verify         Verify toolchain and artifacts, no build
  --ci             CI mode (minimal output, strict errors)
  --go-only        Build Go backend only
  --plugin-only    Build plugin only
  --clean          Clean build artifacts

Examples:
  bun run build              Full build
  bun run build --go-only    Build only backend
  bun run build --ci         CI-friendly build
  bun run build --verify     Check environment
  bun run build --clean      Remove artifacts
`)
}

function main(): void {
  const args = argv.slice(2)

  if (args.includes("--help")) {
    usage()
    return
  }

  if (args.includes("--clean")) {
    clean()
    return
  }

  const ci = args.includes("--ci")
  const verify = args.includes("--verify")
  const goOnly = args.includes("--go-only")
  const pluginOnly = args.includes("--plugin-only")

  // 验证模式
  if (verify) {
    verifyOnly()
    return
  }

  // 检查工具链
  checkBunVersion()
  checkGoVersion()

  if (!goOnly && !pluginOnly) {
    clean()
  } else if (!pluginOnly) {
    log("Skipping plugin build (--go-only)")
  } else if (!goOnly) {
    log("Skipping Go build (--plugin-only)")
  }

  // Go 构建
  if (!pluginOnly) buildGo()

  // 插件构建
  if (!goOnly) buildPlugin()

  log("")
  log("=== Build complete ===")
  log("")
  log("To register the plugin, add to opencode.json:")
  log(`  "command": "${GO_BIN}"`)
  log(`  "path": "${PLUGIN_OUT}"`)
}

main()
