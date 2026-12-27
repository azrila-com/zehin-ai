#!/usr/bin/env node
// Shows what the browser recalculates in the style of the page:
//   1. for one click on the Tasks tab, with the rules of the style sheet that caused it;
//   2. while the pointer moves over the messages of Chat.
//
//   node perf/style.mjs [--target https://localhost:8443]
//
// The trace of part 1 records every invalidation, which makes that click several times
// slower than usual. Read the counts of part 1, and the times of part 2.

import { parseArgs } from "node:util"
import { chatOf, listed, places } from "./lib/clicks.mjs"
import { discover } from "./lib/facts.mjs"
import { calm, openSession } from "./lib/session.mjs"

const { values } = parseArgs({
  options: { target: { type: "string", default: process.env.PERF_TARGET ?? "https://localhost:8443" } },
})

const facts = await discover(values.target)
const session = await openSession({ target: values.target, names: facts.names, boot: chatOf(facts.first) })
const { page } = session
const at = places(session, facts)
const cdp = await page.context().newCDPSession(page)
const settle = () => page.evaluate(() => window.__perf.idle(500, 45000))

await cdp.send("Performance.enable")
await session.load("Load the app", "/")
await settle()

async function open(name, spec) {
  const watching = page.evaluate((wanted) => window.__perf.watch(wanted), { ...spec, fromClick: true })

  await at.tab(name).click()

  const seen = await watching

  await settle()

  return seen.painted - seen.click
}

// The data of the tab is in the cache after one visit.
await open("Tasks", at.tasks)
await open("Threads", listed)

const events = []
const ended = new Promise((resolve) => cdp.once("Tracing.tracingComplete", resolve))

cdp.on("Tracing.dataCollected", ({ value }) => events.push(...value))

await cdp.send("Tracing.start", {
  transferMode: "ReportEvents",
  traceConfig: {
    includedCategories: [
      "devtools.timeline",
      "disabled-by-default-devtools.timeline",
      "disabled-by-default-devtools.timeline.invalidationTracking",
    ],
  },
})

const traced = await open("Tasks", at.tasks)

await cdp.send("Tracing.end")
await ended

const total = (list) => (list.reduce((sum, event) => sum + event.dur, 0) / 1000).toFixed(1)
const passes = events.filter((event) => event.name === "UpdateLayoutTree" && event.ph === "X")
const layouts = events.filter((event) => event.name === "Layout" && event.ph === "X")
const most = Math.max(0, ...passes.map((event) => event.args?.elementCount ?? 0))

console.log("## One click on the Tasks tab, data in the cache, traced\n")
console.log(`Click to content with the trace running: ${Math.round(traced)} ms.`)
console.log(
  `Style: ${passes.length} passes, ${total(passes)} ms, at most ${most} elements in one pass. Layout: ${layouts.length} passes, ${total(layouts)} ms.`,
)

function counted(list) {
  const seen = new Map()

  for (const item of list) seen.set(item, (seen.get(item) ?? 0) + 1)

  return [...seen].sort((a, b) => b[1] - a[1])
}

const invalidated = events.filter((event) => event.name === "StyleRecalcInvalidationTracking")
const reasons = counted(
  invalidated.map(({ args }) =>
    [args?.data?.reason, args?.data?.extraData, args?.data?.nodeName?.slice(0, 50)].filter(Boolean).join(", "),
  ),
)

console.log(`\nElements whose style was marked for recalculation: ${invalidated.length}. The most frequent:\n`)

for (const [reason, count] of reasons.slice(0, 6)) console.log(`- ${count} × ${reason}`)

const selectors = counted(
  events
    .filter((event) => event.name === "StyleInvalidatorInvalidationTracking")
    .flatMap((event) => (event.args?.data?.selectors ?? []).map((entry) => entry.selector ?? JSON.stringify(entry))),
)

console.log("\nThe selectors of the style sheet behind them:\n")

for (const [selector, count] of selectors.slice(0, 6)) console.log(`- ${count} × \`${selector.slice(0, 200)}\``)

if (selectors.length === 0) console.log("- none")

// Part 2: the pointer moves down over the visible messages of Chat.
const metrics = async () =>
  Object.fromEntries((await cdp.send("Performance.getMetrics")).metrics.map((metric) => [metric.name, metric.value]))
const box = await page.locator("main section").first().boundingBox()
const x = box.x + box.width / 2

console.log("\n## The pointer moves over the messages of Chat\n")

for (const round of [1, 2, 3]) {
  await calm(Number(process.env.PERF_QUIET ?? 12), 20000)
  await page.mouse.move(x, box.y + 20)
  await page.waitForTimeout(300)

  const before = await metrics()
  const crossed = new Set()

  for (let y = box.y + 20; y < box.y + box.height - 140; y += 8) {
    await page.mouse.move(x, y)
    await page.waitForTimeout(16)

    const under = await page.evaluate(() =>
      document.querySelector("[data-message]:hover")?.getAttribute("data-message"),
    )

    if (under) crossed.add(under)
  }

  const after = await metrics()
  const spent = (name) => Math.round((after[name] - before[name]) * 1000)

  console.log(
    `- round ${round}: ${crossed.size} messages under the pointer, style ${spent("RecalcStyleDuration")} ms, layout ${spent("LayoutDuration")} ms`,
  )
}

await session.close()
