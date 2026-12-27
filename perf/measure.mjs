#!/usr/bin/env node
// Measures how long the web app needs from a click to the content on screen.
// It drives Chromium against the test server of `perf/README.md`, which holds the
// data of `perf/seed.mjs`, once without added delay and once per added round trip.
//
//   node perf/measure.mjs                       every part, round trips 0, 100 and 300 ms
//   node perf/measure.mjs --round-trips 100 --runs 1 --only clicks
//   node perf/measure.mjs --only clicks --short     only the clicks inside a project
//   node perf/measure.mjs --append --out DIR        add the runs to the results that DIR already holds,
//                                                   to measure two builds in turns
//
// The numbers go to `perf/results/` as `raw.json` and `summary.md`.

import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"
import { parseArgs } from "node:util"
import { clicks, firstVisits } from "./lib/clicks.mjs"
import { discover } from "./lib/facts.mjs"
import { live } from "./lib/live.mjs"
import { report } from "./lib/report.mjs"
import { scaling } from "./lib/scaling.mjs"
import { calm } from "./lib/session.mjs"

const here = dirname(fileURLToPath(import.meta.url))

const { values } = parseArgs({
  options: {
    target: { type: "string", default: process.env.PERF_TARGET ?? "https://localhost:8443" },
    "round-trips": { type: "string", default: "0,100,300" },
    runs: { type: "string", default: "3" },
    only: { type: "string", default: "clicks,scaling,live" },
    megabits: { type: "string", default: "0" },
    short: { type: "boolean", default: false },
    append: { type: "boolean", default: false },
    out: { type: "string", default: join(here, "results") },
  },
})

const parts = values.only.split(",")
const roundTrips = values["round-trips"].split(",").map(Number)
const runs = Number(values.runs)
const megabits = Number(values.megabits)
const shots = join(values.out, "shots")

mkdirSync(values.out, { recursive: true })

const facts = await discover(values.target)
const kept = join(values.out, "raw.json")
const earlier = values.append && existsSync(kept) ? JSON.parse(readFileSync(kept, "utf8")) : null
const results = earlier ?? {
  target: values.target,
  at: new Date().toISOString(),
  megabits,
  facts: facts.summary,
  clicks: [],
  scaling: [],
  live: [],
}
const done = Math.max(0, ...results.clicks.map((step) => step.run), ...results.scaling.map((step) => step.run))

const save = () => {
  writeFileSync(join(values.out, "raw.json"), JSON.stringify(results, null, 1))
  writeFileSync(join(values.out, "summary.md"), report(results))
}

if (parts.includes("clicks")) {
  for (const roundTrip of roundTrips) {
    for (let run = 1; run <= runs; run++) {
      for (const visit of values.short ? [clicks] : [clicks, firstVisits]) {
        const waiting = await calm()

        console.log(
          `${visit.name}: round trip ${roundTrip} ms, run ${run} of ${runs}${waiting === null ? "" : `, ${waiting}% of the last 10 s a task waited for a processor`}`,
        )

        const steps = await visit({ target: values.target, facts, roundTrip, megabits, shots, short: values.short })

        results.clicks.push(...steps.map((step) => ({ ...step, run: done + run })))
        save()
      }
    }
  }
}

if (parts.includes("scaling")) {
  for (let run = 1; run <= runs; run++) {
    await calm()
    console.log(`scaling: run ${run} of ${runs}`)
    results.scaling.push(
      ...(await scaling({ target: values.target, facts, shots })).map((step) => ({ ...step, run: done + run })),
    )
    save()
  }
}

if (parts.includes("live")) {
  for (const roundTrip of roundTrips) {
    await calm()
    console.log(`live: round trip ${roundTrip} ms`)
    results.live.push(...(await live({ target: values.target, facts, roundTrip })))
    save()
  }
}

save()
console.log(`Wrote ${join(values.out, "summary.md")}`)
