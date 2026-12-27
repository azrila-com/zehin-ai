#!/usr/bin/env node
// Counts what it costs to fetch every resource of every project once, as a page that
// polls "everything" at an interval would do: the requests, the bytes as they are sent
// today, the bytes with gzip, and the time on the server without any network delay.
//
//   node perf/everything.mjs [--target https://localhost:8443] [--pid 1234 --pid 5678]
//
// With `--pid` (Linux) it also prints the processor time that those processes spent on
// one round, for example the server and the PostgreSQL backend.

import { readFileSync } from "node:fs"
import { parseArgs } from "node:util"
import { gzipSync } from "node:zlib"
import { request } from "playwright-core"
import { deviceToken } from "./seed.mjs"

const { values } = parseArgs({
  options: {
    target: { type: "string", default: process.env.PERF_TARGET ?? "https://localhost:8443" },
    pid: { type: "string", multiple: true, default: [] },
    rounds: { type: "string", default: "3" },
  },
})

const cookie = values.target.startsWith("https") ? "__Host-zehin_session" : "zehin_session"
const client = await request.newContext({
  baseURL: values.target,
  ignoreHTTPSErrors: true,
  extraHTTPHeaders: { cookie: `${cookie}=${deviceToken}` },
})

async function get(path) {
  const started = performance.now()
  const response = await client.get(path)
  const body = await response.body()

  if (!response.ok()) throw new Error(`GET ${path} answered ${response.status()}`)

  return {
    path,
    bytes: body.length,
    packed: gzipSync(body).length,
    time: performance.now() - started,
    data: JSON.parse(body),
  }
}

// Processor time of a process and its threads so far, in milliseconds (Linux, 100 ticks per second).
function spent(pid) {
  const fields = readFileSync(`/proc/${pid}/stat`, "utf8").split(") ").at(-1).split(" ")

  return (Number(fields[11]) + Number(fields[12])) * 10
}

const all = (await get("/api/projects")).data
const shared = ["/api/session", "/api/projects", "/api/inbox", "/api/providers", "/api/version"]
const perProject = ["", "/chat", "/threads", "/tasks", "/context", "/connections", "/access", "/environment"]

async function round() {
  const rows = []
  const account = {
    name: "(shared: session, projects, inbox, providers, version)",
    requests: 0,
    bytes: 0,
    packed: 0,
    time: 0,
    threads: 0,
    small: 0,
    smallRequests: 0,
  }

  for (const path of shared) add(account, await get(path), true)

  rows.push(account)

  for (const project of all) {
    const row = {
      name: project.name,
      requests: 0,
      bytes: 0,
      packed: 0,
      time: 0,
      threads: 0,
      small: 0,
      smallRequests: 0,
    }

    for (const part of perProject) {
      const answer = await get(`/api/projects/${project.id}${part}`)

      add(row, answer, part !== "/chat")

      if (part === "/threads") {
        row.threads = answer.data.length

        for (const thread of answer.data) add(row, await get(`/api/projects/${project.id}/threads/${thread.id}`), false)
      }
    }

    rows.push(row)
  }

  return rows
}

function add(row, answer, small) {
  row.requests++
  row.bytes += answer.bytes
  row.packed += answer.packed
  row.time += answer.time

  if (small) {
    row.small += answer.bytes
    row.smallRequests++
  }
}

await round()

const before = values.pid.map(spent)
const started = performance.now()
let rows

for (let count = 0; count < Number(values.rounds); count++) rows = await round()

const wall = (performance.now() - started) / Number(values.rounds)
const used = values.pid.map((pid, index) => (spent(pid) - before[index]) / Number(values.rounds))

await client.dispose()

const kb = (bytes) => `${Math.round(bytes / 1000)} kB`
const sum = (key) => rows.reduce((total, row) => total + row[key], 0)

console.log(
  "| Project | Threads | Requests | Bytes today | With gzip | Of that the small resources (no conversation) | Time on the server, one after another |",
)
console.log("| --- | ---: | ---: | ---: | ---: | ---: | ---: |")

for (const row of rows) {
  console.log(
    `| ${row.name} | ${row.threads} | ${row.requests} | ${kb(row.bytes)} | ${kb(row.packed)} | ${kb(row.small)} in ${row.smallRequests} | ${Math.round(row.time)} ms |`,
  )
}

console.log(
  `| All | ${sum("threads")} | ${sum("requests")} | ${kb(sum("bytes"))} | ${kb(sum("packed"))} | ${kb(sum("small"))} in ${sum("smallRequests")} | ${Math.round(sum("time"))} ms |`,
)
console.log(`\nOne round took ${Math.round(wall)} ms without network delay (mean of ${values.rounds} rounds).`)

for (const [index, pid] of values.pid.entries()) {
  console.log(`Process ${pid} spent ${Math.round(used[index])} ms of processor time per round.`)
}
