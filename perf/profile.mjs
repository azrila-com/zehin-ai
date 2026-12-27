#!/usr/bin/env node
// Shows where the browser spends the time between a click and the content on screen:
// script, style and layout, and the script time per package.
//
// It needs a build of the web app that is not minified and has source maps, served like
// the usual build (see `perf/README.md`), and the folder that holds the maps:
//
//   node perf/profile.mjs --target https://localhost:8452 --maps /tmp/zehin-perf/builds/profile/assets
//
// The numbers go to `perf/results/profile.md` and `profile.json`.

import { mkdirSync, writeFileSync } from "node:fs"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"
import { parseArgs } from "node:util"
import { chatOf, listed, panelOf, places } from "./lib/clicks.mjs"
import { discover } from "./lib/facts.mjs"
import { openMaps, packageOf } from "./lib/maps.mjs"
import { calm, openSession, pressure } from "./lib/session.mjs"

const here = dirname(fileURLToPath(import.meta.url))

const { values } = parseArgs({
  options: {
    target: { type: "string", default: process.env.PERF_TARGET ?? "https://localhost:8443" },
    maps: { type: "string" },
    runs: { type: "string", default: "3" },
    out: { type: "string", default: join(here, "results") },
  },
})

if (!values.maps) throw new Error("--maps names the folder with the source maps of the build")

// The packages that turn Markdown text into elements.
const markdown =
  /^(react-markdown|remark-|micromark|mdast-|hast-|unist-|unified$|vfile|property-information|devlop|bail|trough|decode-named|character-|html-url|estree-|style-to|inline-style|zwitch|longest-streak|markdown-table|ccount|comma-separated|space-separated|trim-lines|is-plain-obj|extend$)/

function groupOf(name) {
  if (markdown.test(name)) return "Markdown (react-markdown, remark, micromark)"
  if (name === "react-dom" || name === "react" || name === "scheduler") return "React (react-dom, scheduler)"
  if (name.startsWith("@tanstack/")) return "TanStack (router, query)"
  if (name.startsWith("@ui-sdk/") || name === "ui") return "UI components (@ui-sdk, ui)"
  if (name === "web") return "App code (web/src)"
  if (name.startsWith("(")) return name

  return `Other packages`
}

const maps = openMaps(values.maps)
const facts = await discover(values.target)
const home = facts.first
const [long] = facts.threads
const session = await openSession({ target: values.target, names: facts.names, boot: chatOf(home) })
const { page } = session
const at = places(session, facts)
const cdp = await page.context().newCDPSession(page)
const inbox = { all: [{ selector: "main h1", text: "Inbox" }] }

await cdp.send("Performance.enable")
await cdp.send("Profiler.enable")
await cdp.send("Profiler.setSamplingInterval", { interval: 200 })

const metrics = async () =>
  Object.fromEntries((await cdp.send("Performance.getMetrics")).metrics.map((metric) => [metric.name, metric.value]))

// Clicks and waits for the content, like a step of the measurement. With `profiled` it records the time between.
async function click(target, spec, profiled) {
  await calm(Number(process.env.PERF_QUIET ?? 12), 20000)

  const watching = page.evaluate((wanted) => window.__perf.watch(wanted), { ...spec, fromClick: true })
  const before = await metrics()

  if (profiled) await cdp.send("Profiler.start")

  await target.click()

  const seen = await watching
  const profile = profiled ? (await cdp.send("Profiler.stop")).profile : null
  const after = await metrics()

  await page.evaluate(() => window.__perf.idle(500, 45000))

  if (!profiled) return null

  const seconds = (name) => (after[name] - before[name]) * 1000

  return {
    content: seen.painted - seen.click,
    waiting: pressure(),
    task: seconds("TaskDuration"),
    script: seconds("ScriptDuration"),
    style: seconds("RecalcStyleDuration"),
    layout: seconds("LayoutDuration"),
    nodes: after.Nodes,
    ...attribute(profile),
  }
}

// The self time of every function of the profile, by package, and the time below a few named functions.
function attribute(profile) {
  const self = new Map()
  const step = profile.timeDeltas

  for (const [index, id] of profile.samples.entries()) {
    self.set(id, (self.get(id) ?? 0) + (step[index + 1] ?? step[index] ?? 0) / 1000)
  }

  const parent = new Map()

  for (const node of profile.nodes) for (const child of node.children ?? []) parent.set(child, node.id)

  const packages = new Map()
  const functions = new Map()
  const below = new Map()

  const placeOf = (node) => {
    const { functionName, url, lineNumber, columnNumber } = node.callFrame

    if (!url)
      return { name: functionName || "(anonymous)", origin: functionName.startsWith("(") ? functionName : "(browser)" }

    const source = maps.sourceOf(url, lineNumber, columnNumber)

    return { name: functionName || "(anonymous)", origin: source ? packageOf(source) : "(unmapped)" }
  }

  const places = new Map(profile.nodes.map((node) => [node.id, placeOf(node)]))

  // A function of interest counts once: from its outermost call.
  const watched = (place) =>
    (place.origin === "react-markdown" && place.name === "Markdown") ||
    (place.origin === "ui" && /^(Tooltip|Button|ScrollArea)$/.test(place.name)) ||
    (place.origin === "web" &&
      /^(MessageItem|Timeline|Chat|ThreadPanel|StepLine|ThreadRef|Files|Composer|ThreadList|ContextTab|TaskList|ProjectScreen|Sidebar)$/.test(
        place.name,
      ))

  for (const [id, time] of self) {
    const place = places.get(id)

    packages.set(place.origin, (packages.get(place.origin) ?? 0) + time)

    const key = `${place.name} (${place.origin})`

    functions.set(key, (functions.get(key) ?? 0) + time)

    const seen = new Set()

    for (let node = id; node !== undefined; node = parent.get(node)) {
      const above = places.get(node)

      if (watched(above)) seen.add(`${above.name} (${above.origin})`)
    }

    for (const name of seen) below.set(name, (below.get(name) ?? 0) + time)
  }

  const groups = new Map()

  for (const [name, time] of packages) groups.set(groupOf(name), (groups.get(groupOf(name)) ?? 0) + time)

  const sorted = (map) => [...map].sort((a, b) => b[1] - a[1])

  // Who calls the functions that cost the most: per function its callers, nearest first, by time.
  const paths = new Map()
  const costly = new Set(
    sorted(functions)
      .slice(0, 8)
      .map(([key]) => key),
  )

  for (const [id, time] of self) {
    const place = places.get(id)
    const key = `${place.name} (${place.origin})`

    if (!costly.has(key) || key.startsWith("(")) continue

    const chain = []

    for (let node = parent.get(id); node !== undefined && chain.length < 7; node = parent.get(node)) {
      const above = places.get(node)

      if (above.origin !== "react-dom" && above.name !== "(root)") chain.push(`${above.name} (${above.origin})`)
    }

    const path = `${key} ← ${chain.join(" ← ")}`

    paths.set(path, (paths.get(path) ?? 0) + time)
  }

  return {
    groups: sorted(groups),
    packages: sorted(packages).slice(0, 25),
    functions: sorted(functions).slice(0, 25),
    below: sorted(below),
    paths: sorted(paths).slice(0, 12),
  }
}

const scenes = [
  {
    name: `Thread from the list: ${long.messages} messages, data in the cache`,
    before: async () => {
      await click(at.inList(long), panelOf(long))
      await click(at.back(), listed)
    },
    run: () => click(at.inList(long), panelOf(long), true),
    after: () => click(at.back(), listed),
  },
  {
    name: `Tasks tab beside a Chat of ${home.messages} messages, data in the cache`,
    before: async () => {
      await click(at.tab("Tasks"), at.tasks)
      await click(at.tab("Threads"), listed)
    },
    run: () => click(at.tab("Tasks"), at.tasks, true),
    after: () => click(at.tab("Threads"), listed),
  },
  {
    name: `Back to Chat from Inbox: ${home.messages} messages, data in the cache`,
    before: () => click(at.inbox(), inbox),
    run: () => click(at.project(home), chatOf(home), true),
    after: async () => {},
  },
  {
    name: "Back from a thread to the thread list",
    before: () => click(at.inList(long), panelOf(long)),
    run: () => click(at.back(), listed, true),
    after: async () => {},
  },
]

await session.load("load", "/")

const results = []

for (const scene of scenes) {
  for (let run = 1; run <= Number(values.runs); run++) {
    await scene.before()

    const result = await scene.run()

    await scene.after()
    results.push({ name: scene.name, run, ...result })
    console.log(`${scene.name}: run ${run}, ${Math.round(result.content)} ms`)
  }
}

await session.close()

// The run with the median time to the content stands for a scene.
function typical(name) {
  const runs = results.filter((result) => result.name === name).sort((a, b) => a.content - b.content)

  return runs[Math.floor(runs.length / 2)]
}

const ms = (value) => `${Math.round(value)}`
const out = [
  "# Where the time of a click goes\n",
  `Server: ${values.target}. No added delay. Of ${values.runs} runs the one with the median time is shown.\n`,
]

for (const { name } of scenes) {
  const result = typical(name)
  const sampled = result.groups.reduce((sum, [, time]) => sum + time, 0)

  out.push(`## ${name}\n`)
  out.push(
    `Click to content: ${ms(result.content)} ms. Main thread busy: ${ms(result.task)} ms, of that style ${ms(result.style)} ms and layout ${ms(result.layout)} ms. DOM nodes of the page, with text and nodes not yet freed: ${result.nodes}.\n`,
  )
  out.push("| Script time by origin | ms | Share |\n| --- | ---: | ---: |")

  for (const [group, time] of result.groups)
    out.push(`| ${group} | ${ms(time)} | ${Math.round((time / sampled) * 100)}% |`)

  out.push("\n| Time below a function (its outermost call) | ms |\n| --- | ---: |")

  for (const [fn, time] of result.below) out.push(`| \`${fn}\` | ${ms(time)} |`)

  out.push("\n| Package | Self time, ms |\n| --- | ---: |")

  for (const [fn, time] of result.packages.slice(0, 15)) out.push(`| ${fn} | ${ms(time)} |`)

  out.push("\n| Function | Self time, ms |\n| --- | ---: |")

  for (const [fn, time] of result.functions.slice(0, 15)) out.push(`| \`${fn}\` | ${ms(time)} |`)

  out.push("\n| Callers of the costly functions (nearest first, without React itself) | ms |\n| --- | ---: |")

  for (const [path, time] of result.paths) out.push(`| \`${path}\` | ${ms(time)} |`)

  out.push("")
}

mkdirSync(values.out, { recursive: true })
writeFileSync(join(values.out, "profile.json"), JSON.stringify(results, null, 1))
writeFileSync(join(values.out, "profile.md"), `${out.join("\n")}\n`)
console.log(`Wrote ${join(values.out, "profile.md")}`)
