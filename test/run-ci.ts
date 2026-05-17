#!/usr/bin/env bun
import { spawn, spawnSync } from "bun"
import { platform } from "os"

const isWin = platform() === "win32"
const bin = isWin ? "bin/memory-server.exe" : "bin/memory-server"

console.log(`[run-ci] starting ${bin}...`)

const proc = spawn([bin, "--port=3847", "--rate-limit=60"], {
  stdio: ["ignore", "inherit", "inherit"],
})

let ready = false
const deadline = Date.now() + 10000
while (Date.now() < deadline) {
  try {
    const res = await fetch("http://localhost:3847/health")
    if (res.ok) { ready = true; break }
  } catch {}
  await new Promise((resolve) => setTimeout(resolve, 500))
}

if (!ready) {
  console.error("[run-ci] server failed to start within 10s")
  process.exit(1)
}

console.log("[run-ci] server ready, running tests...")

try {
  const result = spawnSync(["bun", "run", "test/integration.ts"], {
    stdio: ["ignore", "inherit", "inherit"],
  })
  if (result.exitCode !== 0) {
    console.error("[run-ci] integration tests failed")
    process.exit(result.exitCode ?? 1)
  }
} finally {
  if (isWin) {
    spawnSync(["taskkill", "/f", "/im", "memory-server.exe"], {
      stdio: ["ignore", "ignore", "ignore"],
    })
  } else {
    proc.kill()
    await new Promise((resolve) => setTimeout(resolve, 500))
    spawnSync(["pkill", "-9", "memory-server"], {
      stdio: ["ignore", "ignore", "ignore"],
    })
  }
}
