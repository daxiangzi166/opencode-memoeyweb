#!/usr/bin/env bun
/**
 * 集成测试 — 验证 P0-P2 修复
 */
import { spawnSync } from "bun"

const BASE = "http://localhost:3847"
let passed = 0
let failed = 0

function pass(msg: string) { console.log(`  PASS: ${msg}`); passed++ }
function fail(msg: string, detail?: string) { console.log(`  FAIL: ${msg}${detail ? " — " + detail : ""}`); failed++ }

async function fetchAPI(path: string, opts?: RequestInit) {
  try {
    const res = await fetch(`${BASE}${path}`, { signal: AbortSignal.timeout(5000), ...opts })
    const text = await res.text()
    let body: any
    try { body = JSON.parse(text) } catch { body = text }
    return { status: res.status, body }
  } catch (e: any) {
    return { status: 0, body: e.message }
  }
}

const tests = [
  async function testHealth() {
    const { status, body } = await fetchAPI("/health")
    if (status === 200 && body.status === "healthy") pass("P0.3: /health returns healthy")
    else fail("P0.3: /health", `status=${status} body=${JSON.stringify(body)}`)
  },

  async function testBadRequest() {
    const { status, body } = await fetchAPI("/api/memories", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "", tags: [] }),
    })
    if (status === 400 && body.message) pass("P1.2: validation error has message field")
    else fail("P1.2: validation error", `status=${status} body=${JSON.stringify(body)}`)
  },

  async function testRequestID() {
    const { status, body } = await fetchAPI("/api/nonexistent-endpoint")
    if (status === 404 && body.request_id) pass("P1.2: error response includes request_id")
    else fail("P1.2: request_id", `body=${JSON.stringify(body)}`)
  },

  async function testListAll() {
    const results = await Promise.all(Array.from({ length: 10 }, () => fetchAPI("/api/memories?scope=all&limit=5")))
    const allOk = results.every(r => r.status === 200)
    if (allOk) pass("P0.1: 10 concurrent listAll all 200")
    else fail("P0.1: concurrent listAll", `${results.filter(r => r.status !== 200).length} failed`)
  },

  async function testCRUD() {
    const create = await fetchAPI("/api/memories", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ content: "test memory", tags: ["test"], scope: "project" }),
    })
    if (create.status !== 201) { fail("CRUD: create", `status=${create.status}`); return }
    const id = create.body.id

    const get = await fetchAPI(`/api/memories/${id}`)
    if (get.status === 200 && get.body.id === id) pass("CRUD: get by id")
    else fail("CRUD: get", `status=${get.status}`)

    const update = await fetchAPI(`/api/memories/${id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ scope: "global", content: "migrated to global" }),
    })
    if (update.status === 200 && update.body.scope === "global") pass("P0.2: cross-scope update")
    else fail("P0.2: cross-scope update", `status=${update.status}`)

    const verify = await fetchAPI(`/api/memories/${id}`)
    if (verify.status === 200 && verify.body.scope === "global" && verify.body.content === "migrated to global")
      pass("P0.2: data intact after migration")
    else fail("P0.2: data after migration", `scope=${verify.body?.scope} content=${verify.body?.content}`)

    const del = await fetchAPI(`/api/memories/${id}`, { method: "DELETE" })
    if (del.status === 200) pass("CRUD: delete")
    else fail("CRUD: delete", `status=${del.status}`)

    const del404 = await fetchAPI(`/api/memories/${id}`, { method: "DELETE" })
    if (del404.status === 404) pass("CRUD: delete non-existent returns 404")
    else fail("CRUD: delete non-existent", `status=${del404.status}`)
  },

  async function testBackup() {
    const { status, body } = await fetchAPI("/api/backup", { method: "POST" })
    if (status === 200 && (body.project_ok || body.global_ok)) pass("BACKUP: trigger backup returns ok")
    else if (status === 200 && !body.project_ok && !body.global_ok) pass("BACKUP: trigger backup (already up-to-date)")
    else fail("BACKUP: trigger backup", `status=${status} body=${JSON.stringify(body)}`)
  },

  async function testRateLimit() {
    const batch = Array.from({ length: 65 }, () => fetchAPI("/api/memories?scope=project&limit=1"))
    const results = await Promise.all(batch)
    const has429 = results.some(r => r.status === 429)
    if (has429) pass("P1.1: rate limit triggers 429")
    else fail("P1.1: rate limit", "no 429 after 65 requests")
  },
]

console.log("=== Integration Tests ===\n")

for (const test of tests) {
  try {
    await test()
  } catch (e: any) {
    fail(test.name, String(e))
  }
}

console.log(`\n=== Results: ${passed} passed, ${failed} failed ===`)
if (failed > 0) process.exit(1)
