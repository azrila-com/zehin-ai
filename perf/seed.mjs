#!/usr/bin/env node
// Fills an empty test database with invented projects that have the size of real use.
// It writes rows directly, so no provider runs. Use it only on a database for tests:
// it removes every project, account, provider and device that the database holds.
//
//   PERF_DATABASE_URL=postgres://… PERF_DATA=/path/to/data node perf/seed.mjs
//
// PERF_DATA is the ZEHIN_DATA folder of the test server. The files of the projects go there.

import { execFileSync, spawnSync } from "node:child_process"
import { createHash } from "node:crypto"
import { mkdirSync, rmSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import { screenshot } from "./lib/png.mjs"
import { createRandom } from "./lib/random.mjs"
import { createWriter } from "./lib/text.mjs"

export const deviceToken = "perf-device-token-not-a-secret"

const database = process.env.PERF_DATABASE_URL
const dataFolder = process.env.PERF_DATA
const marker = Buffer.from("perf-seed")

const minute = 60_000
const hour = 60 * minute
const day = 24 * hour

// The first project is the one that the measurement opens. The others show how the
// totals grow with the number of projects.
const plans = [
  {
    name: "Atlas",
    icon: "rocket",
    color: "blue",
    chat: 600,
    long: [400, 250, 150],
    heavy: [14, 10],
    medium: [80, 60, 45, 36, 30],
    small: 12,
    memories: 30,
    instructions: 6,
    tasks: 8,
    chatPictures: 24,
    library: true,
    waiting: 2,
  },
  {
    name: "Lantern",
    icon: "bolt",
    color: "purple",
    chat: 300,
    medium: [70, 50, 40],
    small: 9,
    memories: 18,
    instructions: 4,
    tasks: 3,
    chatPictures: 8,
  },
  {
    name: "Harbor",
    icon: "server",
    color: "teal",
    chat: 150,
    medium: [60, 30],
    small: 6,
    memories: 12,
    instructions: 3,
    tasks: 2,
    chatPictures: 4,
    waiting: 1,
  },
  {
    name: "Meridian",
    icon: "chart",
    color: "green",
    chat: 60,
    medium: [24],
    small: 4,
    memories: 6,
    instructions: 2,
    tasks: 1,
  },
  { name: "Quill", icon: "book", color: "pink", chat: 20, small: 2, memories: 3, instructions: 1, tasks: 0 },
  {
    name: "Old site",
    icon: "world",
    color: "gray",
    chat: 40,
    small: 3,
    memories: 4,
    instructions: 1,
    tasks: 0,
    archived: true,
  },
]

const threadTools = new Set(["start_thread", "message_thread", "read_thread", "list_threads"])

function main() {
  if (!database || !dataFolder) {
    fail("Set PERF_DATABASE_URL to the test database and PERF_DATA to the data folder of the test server.")
  }

  const owner = query("select encode(password_salt, 'escape') from owner")
  if (owner && owner !== marker.toString() && !process.argv.includes("--replace")) {
    fail("This database has an owner that the seed did not create. Pass --replace only when it is a test database.")
  }

  const random = createRandom(20261226)
  const writer = createWriter(random)
  const now = Date.now()
  const tables = emptyTables()
  const timeline = []
  const disk = []

  const accounts = [
    { id: random.uuid(), connector: "github", name: "acme (test)" },
    { id: random.uuid(), connector: "linear", name: "Acme workspace (test)" },
  ]

  for (const account of accounts) {
    tables.accounts.push([
      account.id,
      account.connector,
      account.name,
      {},
      "perf-not-a-real-secret",
      "",
      at(now - 40 * day),
    ])
  }

  const pictures = Array.from({ length: 10 }, (_, index) =>
    screenshot(random, [120, 180, 260, 340, 420, 520, 640, 800, 1050, 1400][index] * 1000),
  )

  for (const [index, plan] of plans.entries()) {
    buildProject({ plan, index, random, writer, now, tables, timeline, disk, accounts, pictures })
  }

  timeline.sort((a, b) => a.at - b.at)
  for (const [index, item] of timeline.entries()) item.row[item.seq] = index + 1

  tables.owner.push([true, marker, marker, at(now - 45 * day), "done", "Asia/Baku"])
  tables.devices.push(
    [
      random.uuid(),
      createHash("sha256").update(deviceToken).digest(),
      "Perf measurement (Chromium)",
      at(now - 30 * day),
      at(now),
    ],
    [
      random.uuid(),
      createHash("sha256").update("another-device").digest(),
      "Mozilla/5.0 (Macintosh) Test",
      at(now - 20 * day),
      at(now - 2 * hour),
    ],
    [
      random.uuid(),
      createHash("sha256").update("a-phone").digest(),
      "Mozilla/5.0 (iPhone) Test",
      at(now - 9 * day),
      at(now - 3 * day),
    ],
  )
  tables.providers.push(
    [
      "claude",
      "2.4.1",
      "perf-not-a-real-token",
      null,
      [{ name: "5 hours", used: 23.5, resetsAt: at(now + 3 * hour) }],
      at(now - hour),
      null,
    ],
    ["codex", null, null, null, null, null, null],
  )

  load(tables, timeline.length)
  store(disk)
  report(tables, disk)
}

function buildProject({ plan, index, random, writer, now, tables, timeline, disk, accounts, pictures }) {
  const { int, pick, chance, uuid } = random
  const project = uuid()
  const started = now - (32 - index * 3) * day
  const model = ["claude", "claude-opus-5-6", "high"]
  const files = []

  tables.projects.push([
    project,
    plan.name,
    writer.paragraph(2),
    null,
    null,
    "claude",
    plan.archived ? at(now - 6 * day) : null,
    false,
    true,
    true,
    false,
    "limited",
    ["api.example.com", "registry.example.com"],
    "NODE_ENV=test\nDATABASE_URL=postgres://app@db.example.com/app",
    "npm install --global typescript\ngo install example.com/tools/lint@latest",
    0,
    "",
    at(started),
    ...model,
    "claude",
    "claude-sonnet-5-6",
    "medium",
    plan.icon,
    plan.color,
  ])

  if (!plan.archived) {
    tables.project_accounts.push([project, accounts[0].id, at(started)])
    if (index === 0) tables.project_accounts.push([project, accounts[1].id, at(started)])

    for (const repository of ["acme/atlas-api", "acme/atlas-web", "acme/atlas-docs"].slice(0, index === 0 ? 3 : 1)) {
      tables.project_resources.push([project, accounts[0].id, repository, repository, at(started)])
    }
  }

  function keep(table, row, seq, time) {
    tables[table].push(row)
    timeline.push({ row, seq, at: time })
  }

  function picture(time, message, thread, parent = null) {
    const id = uuid()
    const content = pick(pictures)
    const name = `Screenshot ${new Date(time).toISOString().slice(0, 16).replace("T", " at ").replace(":", ".")}.png`

    files.push([id, project, parent, false, name, content.length, "image/png", message, thread, at(time)])
    disk.push({ project, id, content })
  }

  function document(time, name, type, bytes, message, thread, parent = null) {
    const id = uuid()

    files.push([id, project, parent, false, name, bytes, type, message, thread, at(time)])
    disk.push({ project, id, content: Buffer.from(writer.report("huge").padEnd(bytes, " ").slice(0, bytes)) })
  }

  function step({ thread, time, calls, about = [], state = "done", output = "", limit = day }) {
    const id = uuid()
    const shown = thread ? calls : calls.filter((call) => !threadTools.has(call.name))
    const length = Math.min(limit, int(20, 240) * 1000 + calls.length * 4000)
    const row = [
      id,
      0,
      project,
      thread,
      "claude",
      thread ? "claude-sonnet-5-6" : "claude-opus-5-6",
      thread ? "medium" : "high",
      state,
      writer.summary(shown),
      output,
      calls,
      state === "failed" ? "Claude Code ended with exit code 1. The connection to the API was reset." : null,
      createHash("sha256").update(id).digest("hex"),
      1,
      at(time),
      at(time + length),
      about,
    ]

    keep("steps", row, 1, time)

    return { id, ended: time + length }
  }

  function message({ thread, author, body, time, step: read, replyTo = null, quotes = [] }) {
    const id = uuid()

    keep("messages", [id, 0, project, thread, author, body, replyTo, quotes, [], read, at(time)], 1, time)

    return id
  }

  function settled({ thread, step: source, time }) {
    const kind = pick(["tool", "tool", "tool", "question", "environment"])
    const tool = pick(["create_pull_request", "publish_branch", "add_issue_comment", "merge_pull_request"])
    const choice = {
      tool: pick(["once", "once", "always", "deny"]),
      question: "answer",
      environment: pick(["once", "always"]),
    }[kind]

    const payload = {
      tool: {
        connector: "GitHub",
        account: accounts[0].name,
        tool: tool.replaceAll("_", " "),
        content: writer.paragraph(3),
        inputs: {
          owner: "acme",
          repo: "atlas-api",
          title: writer.sentence(),
          body: writer.answer("medium"),
          head: "zehin/fix",
          base: "main",
        },
        connectorId: "github",
        accountId: accounts[0].id,
        toolId: tool,
      },
      question: { question: `${writer.sentence()} ${writer.paragraph(2)}` },
      environment: { reason: writer.paragraph(3) },
    }[kind]

    const title = {
      tool: `${capitalize(tool.replaceAll("_", " "))} in acme/atlas-api`,
      question: writer.sentence(),
      environment: "Run code in an environment",
    }[kind]
    const decision = { choice, ...(kind === "question" ? { answer: writer.request() } : {}) }
    const closed = chance(0.08)

    keep(
      "requests",
      [
        uuid(),
        0,
        project,
        thread,
        source,
        kind,
        title,
        payload,
        closed ? "closed" : "settled",
        closed ? null : decision,
        closed
          ? "A new step started."
          : pick(["Done.", "The service accepted the call.", "The owner denied the call.", null]),
        false,
        null,
        at(time),
      ],
      1,
      time,
    )
  }

  function waiting({ thread, time }) {
    const question = thread === null

    keep(
      "requests",
      [
        uuid(),
        0,
        project,
        thread,
        null,
        question ? "question" : "tool",
        question ? writer.sentence() : "Create pull request in acme/atlas-api",
        question
          ? { question: `${writer.sentence()} ${writer.paragraph(2)}` }
          : {
              connector: "GitHub",
              account: accounts[0].name,
              tool: "create pull request",
              content: writer.paragraph(3),
              inputs: { owner: "acme", repo: "atlas-api", title: writer.sentence(), body: writer.answer("long") },
              connectorId: "github",
              accountId: accounts[0].id,
              toolId: "create_pull_request",
            },
        "open",
        null,
        null,
        false,
        null,
        at(time),
      ],
      1,
      time,
    )
  }

  // The conversation of one thread: a message arrives, a step runs, the thread reports.
  function buildThread({ name, count, heavy, created, state }) {
    const id = uuid()
    const environment = heavy || chance(0.6)
    const repositories = environment ? [{ account: accounts[0].id, resource: "acme/atlas-api" }] : []
    const branch = environment ? `zehin/${name.toLowerCase().replaceAll(/[^a-z0-9]+/g, "-")}-${uuid().slice(0, 6)}` : ""
    const turns = ["start"]

    // A turn brings one report, and one message before it unless the thread continues by itself.
    for (let written = 1; written < count; written += turns.at(-1) === "none" ? 1 : 2) {
      turns.push(pick(["coordinator", "coordinator", "coordinator", "owner", "owner", "none"]))
    }

    // The turns fill the time between the start of the thread and one hour ago.
    const slot = Math.min(4 * hour, (now - hour - created) / turns.length)
    let time = created + minute

    for (const from of turns) {
      const calls = Array.from({ length: heavy ? int(150, 400) : int(6, 38) }, (_, call) =>
        environment
          ? writer.shellCall(`toolu_${uuid().slice(0, 18)}_${call}`, heavy)
          : writer.gatewayCall(`toolu_${uuid().slice(0, 18)}_${call}`, []),
      )
      const size =
        count >= 150 ? pick(["medium", "medium", "long", "long", "huge"]) : pick(["medium", "long", "long", "huge"])
      const body = writer.report(size)

      if (from === "coordinator") {
        message({
          thread: id,
          author: "coordinator",
          body: `${writer.paragraph(2)}\n\n${writer.bullets(int(2, 4))}`,
          time,
          step: null,
        })
      }

      const ran = step({
        thread: id,
        time: time + 3000,
        calls,
        output: body,
        limit: slot / 2,
      })

      if (from === "owner") {
        const sent = message({ thread: id, author: "owner", body: writer.request(), time, step: ran.id })
        if (chance(0.25)) picture(time, sent, id)
      }

      if (chance(0.12)) settled({ thread: id, step: ran.id, time: time + 4000 })

      message({ thread: id, author: "thread", body, time: ran.ended, step: ran.id })

      time += slot
    }

    if (state === "waiting-on-you") waiting({ thread: id, time: time + minute })

    if (chance(0.45)) {
      picture(time, null, id)
      if (chance(0.5)) picture(time, null, id)
      document(time, `${name}.md`.toLowerCase().replaceAll(" ", "-"), "text/markdown", int(4, 40) * 1000, null, id)
    }

    keep(
      "threads",
      [
        id,
        0,
        project,
        name,
        writer.assignment(),
        environment,
        state === "waiting-on-others" ? "The review of pull request 214 on the code host." : null,
        state === "waiting-on-others" && chance(0.5) ? at(now + 6 * hour) : null,
        repositories,
        branch,
        `perf-${uuid()}`,
        null,
        null,
        "claude",
        state === "resolved" ? at(Math.min(time, now - hour)) : null,
        at(created),
        null,
        null,
        null,
      ],
      1,
      created,
    )

    return { id, name, environment, branch, repository: repositories[0]?.resource, last: time }
  }

  const sizes = [
    ...(plan.long ?? []).map((count) => ({ count })),
    ...(plan.heavy ?? []).map((count) => ({ count, heavy: true })),
    ...(plan.medium ?? []).map((count) => ({ count })),
    ...Array.from({ length: plan.small ?? 0 }, () => ({ count: int(4, 16) })),
  ]

  // Chat: the owner writes, a step of the coordinator runs, the coordinator answers.
  // Threads start along the way, and their reports bring further answers.
  const threads = []
  const span = (plan.archived ? 8 : 30 - index * 3) * day
  const pause = span / plan.chat
  const pictured = new Set(Array.from({ length: plan.chatPictures ?? 0 }, () => int(0, plan.chat / 2)))
  let time = started + hour
  let written = 0
  let exchange = 0
  let answer = null

  while (written < plan.chat) {
    const due = threads.length < sizes.length && written >= (threads.length * plan.chat * 0.9) / sizes.length
    const reported = !due && threads.length > 0 && chance(0.3)
    const about = []

    if (!reported) {
      const quoted = answer && chance(0.06)
      const sent = { thread: null, author: "owner", body: writer.request(), time }

      if (quoted) sent.quotes = [{ message: answer.id, text: answer.body.slice(0, 120), note: writer.sentence() }]
      else if (answer && chance(0.06)) sent.replyTo = answer.id

      answer = { ...answer, pending: sent }
      written++
    } else {
      about.push(...writer.some(threads, chance(0.2) ? 2 : 1).map((thread) => thread.id))
    }

    const calls = Array.from({ length: int(0, 9) }, (_, call) =>
      writer.gatewayCall(`toolu_${uuid().slice(0, 18)}_${call}`, threads),
    )

    if (due) {
      const spec = sizes[threads.length]
      const left = sizes.length - threads.length
      const state =
        left <= (plan.waiting ?? 0)
          ? "waiting-on-you"
          : chance(0.4)
            ? "resolved"
            : chance(0.2)
              ? "waiting-on-others"
              : "idle"
      const thread = buildThread({
        name: writer.topic(threads.length + index * 7),
        ...spec,
        created: time + 20_000,
        state,
      })

      threads.push(thread)
      about.push(thread.id)
      calls.push({
        id: `toolu_${uuid().slice(0, 18)}`,
        name: "start_thread",
        input: { name: thread.name },
        output: `Thread "${thread.name}" started.`,
      })
    }

    const body = writer.answer()
    const ran = step({ thread: null, time: time + 2000, calls, about, output: body })

    if (answer?.pending) {
      const sent = message({ ...answer.pending, step: ran.id })
      if (pictured.has(exchange)) for (let count = int(1, 3); count > 0; count--) picture(time, sent, null)
    }

    if (chance(0.1)) settled({ thread: null, step: ran.id, time: time + 30_000 })

    if (chance(0.04)) {
      const kind = pick(["memory", "memory", "memory", "instruction", "status"])
      keep("notes", [uuid(), 0, project, kind, writer.sentence(), at(time + 40_000)], 1, time + 40_000)
    }

    answer = { id: message({ thread: null, author: "coordinator", body, time: ran.ended, step: ran.id }), body }
    written++
    exchange++

    time = Math.max(ran.ended + minute, time + pause * (0.5 + random.next()))
  }

  if (plan.waiting) waiting({ thread: null, time: time + minute })

  for (let count = 0; count < plan.instructions; count++) {
    tables.instructions.push([uuid(), project, writer.sentence(), at(started + count * day)])
  }
  for (let count = 0; count < plan.memories; count++) {
    tables.memories.push([
      uuid(),
      project,
      chance(0.3) ? writer.paragraph(3) : writer.sentence(),
      at(started + count * 6 * hour),
    ])
  }

  for (let count = 0; count < plan.tasks; count++) {
    const trigger = ["schedule", "schedule", "schedule", "event", "schedule", "check", "event", "schedule"][count % 8]
    const occurs = {
      schedule: pick(["Every weekday at 09:00", "Every Monday at 08:30", "Every day at 18:00"]),
      event: "When a pull request opens in acme/atlas-api",
      check: "Every 30 minutes, when the result changes",
    }[trigger]

    tables.tasks.push([
      uuid(),
      project,
      `${writer.topic(count + 11)} check`,
      writer.paragraph(3),
      trigger,
      occurs,
      trigger === "schedule" ? "0 9 * * 1-5" : null,
      trigger === "check" ? 30 : null,
      trigger === "schedule" ? null : "github",
      trigger === "schedule" ? null : accounts[0].id,
      trigger === "event" ? ["pull_request.opened"] : [],
      trigger === "check" ? "list_pull_requests" : null,
      trigger === "check" ? { owner: "acme", repo: "atlas-api", state: "open" } : null,
      null,
      true,
      plan.archived || count % 4 === 3,
      trigger === "event" ? null : at(now + (20 + count) * day),
      at(now - (count + 1) * day),
      at(started + count * day),
    ])
  }

  for (const tool of ["create_pull_request", "publish_branch", "add_issue_comment"].slice(0, index === 0 ? 3 : 1)) {
    tables.allowlist.push([project, accounts[0].id, tool, at(started + 2 * day)])
  }
  tables.allowlist.push([project, "environment", "start", at(started + day)])

  if (plan.library) {
    const folders = ["specs", "designs", "exports"].map((name) => {
      const id = uuid()
      files.push([id, project, null, true, name, 0, "", null, null, at(started + day)])

      return id
    })

    for (let count = 0; count < 6; count++)
      document(started + 2 * day, `spec-${count + 1}.md`, "text/markdown", int(3, 30) * 1000, null, null, folders[0])
    for (let count = 0; count < 8; count++) picture(started + 3 * day + count * hour, null, null, folders[1])
    for (let count = 0; count < 5; count++)
      document(started + 4 * day, `export-${count + 1}.csv`, "text/csv", int(20, 400) * 1000, null, null, folders[2])
    for (let count = 0; count < 4; count++)
      document(started + 5 * day, `notes-${count + 1}.txt`, "text/plain", int(1, 12) * 1000, null, null)
  }

  tables.files.push(...files)

  for (const thread of threads) {
    if (thread.environment)
      disk.push({ project, thread: thread.id, repository: thread.repository, branch: thread.branch })
  }
}

function emptyTables() {
  return {
    owner: [],
    devices: [],
    providers: [],
    accounts: [],
    projects: [],
    project_accounts: [],
    project_resources: [],
    threads: [],
    steps: [],
    messages: [],
    requests: [],
    notes: [],
    instructions: [],
    memories: [],
    files: [],
    tasks: [],
    allowlist: [],
  }
}

const columns = {
  owner: "singleton, password_salt, password_hash, created_at, wizard, time_zone",
  devices: "id, token_hash, user_agent, created_at, last_seen_at",
  providers: "name, version, token, api_key, usage, usage_at, limited_until",
  accounts: "id, connector, name, settings, secret, identity, created_at",
  projects:
    "id, name, goal, claude_session, codex_session, last_provider, archived_at, restoring, notify_requests, notify_problems, notify_resolved, network, domains, variables, setup, rebuilds, cache, created_at, coordinator_provider, coordinator_model, coordinator_effort, thread_provider, thread_model, thread_effort, icon, color",
  project_accounts: "project_id, account_id, created_at",
  project_resources: "project_id, account_id, resource, label, created_at",
  threads:
    "id, seq, project_id, name, assignment, environment, waiting_on, waiting_until, repositories, branch, secret, claude_session, codex_session, last_provider, resolved_at, created_at, provider, model, effort",
  steps:
    "id, seq, project_id, thread_id, provider, model, effort, state, summary, output, log, error, context, attempt, started_at, ended_at, threads",
  messages: "id, seq, project_id, thread_id, author, body, reply_to, quotes, mentions, step_id, created_at",
  requests:
    "id, seq, project_id, thread_id, step_id, kind, title, payload, state, decision, outcome, unchecked, acts_at, created_at",
  notes: "id, seq, project_id, kind, body, created_at",
  instructions: "id, project_id, body, created_at",
  memories: "id, project_id, body, created_at",
  files: "id, project_id, parent_id, folder, name, size, media_type, message_id, thread_id, created_at",
  tasks:
    "id, project_id, name, instructions, trigger, occurs, schedule, minutes, connector, account_id, events, tool, inputs, result, approved, paused, next_at, last_at, created_at",
  allowlist: "project_id, connector, tool, created_at",
}

// Columns that hold a PostgreSQL array. Every other array or object goes in as JSON.
const arrays = { projects: [12], steps: [16], tasks: [10] }

function load(tables, last) {
  const parts = ["begin;", "truncate projects, accounts, providers, devices, owner, setup_token cascade;"]

  for (const [table, rows] of Object.entries(tables)) {
    if (rows.length === 0) continue

    parts.push(`copy ${table} (${columns[table]}) from stdin;`)
    for (const row of rows)
      parts.push(row.map((value, index) => encode(value, arrays[table]?.includes(index))).join("\t"))
    parts.push("\\.")
  }

  parts.push(`select setval('timeline', ${last});`, "commit;", "analyze;")

  const loaded = spawnSync("psql", [database, "--quiet", "--set", "ON_ERROR_STOP=1", "--file", "-"], {
    input: parts.join("\n"),
    encoding: "utf8",
    maxBuffer: 1 << 30,
  })

  if (loaded.status !== 0) fail(loaded.stderr || "psql did not load the rows.")
}

function encode(value, list) {
  if (value === null || value === undefined) return "\\N"
  if (typeof value === "boolean") return value ? "t" : "f"
  if (typeof value === "number") return String(value)
  if (Buffer.isBuffer(value)) return `\\\\x${value.toString("hex")}`
  if (list) return escaped(`{${value.map((item) => JSON.stringify(item)).join(",")}}`)
  if (typeof value === "object") return escaped(JSON.stringify(value))

  return escaped(value)
}

function escaped(text) {
  return text.replaceAll("\\", "\\\\").replaceAll("\n", "\\n").replaceAll("\r", "\\r").replaceAll("\t", "\\t")
}

function store(disk) {
  rmSync(join(dataFolder, "projects"), { recursive: true, force: true })

  for (const item of disk) {
    if (item.content) {
      const folder = join(dataFolder, "projects", item.project, "files")

      mkdirSync(folder, { recursive: true })
      writeFileSync(join(folder, item.id), item.content)
      continue
    }

    // A code thread has a saved repository on the server. The thread view asks git for its branch.
    const saved = join(dataFolder, "projects", item.project, "git", item.thread, `${item.repository}.git`)
    const git = (...args) => execFileSync("git", ["--git-dir", saved, ...args], { encoding: "utf8" }).trim()

    mkdirSync(saved, { recursive: true })
    execFileSync("git", ["init", "--quiet", "--bare", saved])

    const tree = git("hash-object", "-w", "-t", "tree", "/dev/null")
    const commit = git("-c", "user.name=Perf", "-c", "user.email=perf@example.com", "commit-tree", tree, "-m", "Seed")

    git("update-ref", `refs/heads/${item.branch}`, commit)
  }
}

function report(tables, disk) {
  const bytes = disk.reduce((sum, item) => sum + (item.content?.length ?? 0), 0)
  const counts = Object.entries(tables)
    .map(([table, rows]) => `${table} ${rows.length}`)
    .join(", ")

  console.log(`Loaded: ${counts}.`)
  console.log(
    `Wrote ${disk.filter((item) => item.content).length} files, ${(bytes / 1e6).toFixed(1)} MB, to ${dataFolder}.`,
  )
}

function query(sql) {
  const asked = spawnSync("psql", [database, "--tuples-only", "--no-align", "--command", sql], { encoding: "utf8" })
  if (asked.status !== 0) fail(asked.stderr)

  return asked.stdout.trim()
}

function at(time) {
  return new Date(time).toISOString()
}

function capitalize(text) {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

function fail(text) {
  console.error(text)
  process.exit(1)
}

if (import.meta.main) main()
