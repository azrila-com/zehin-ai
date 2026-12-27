#!/usr/bin/env node
// Puts the results of several measurements beside each other: one column per folder
// that `measure.mjs --out` wrote, one row per click. Each cell is the median time to the
// content of the runs, with the fastest run in brackets.
//
//   node perf/compare.mjs --round-trip 100 today=perf/results/today changed=perf/results/changed

import { readFileSync } from "node:fs"
import { join } from "node:path"
import { parseArgs } from "node:util"

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    "round-trip": { type: "string", default: "0" },
    field: { type: "string", default: "content" },
    match: { type: "string", default: "" },
  },
})

const roundTrip = Number(values["round-trip"])
const wanted = new RegExp(values.match, "i")

const sets = positionals.map((entry) => {
  const [label, folder] = entry.includes("=") ? entry.split("=") : [entry, entry]

  return { label, results: JSON.parse(readFileSync(join(folder, "raw.json"), "utf8")) }
})

function median(numbers) {
  const sorted = numbers.toSorted((a, b) => a - b)
  const middle = Math.floor(sorted.length / 2)

  return sorted.length % 2 === 1 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2
}

const read = (step) => values.field.split(".").reduce((value, key) => value?.[key], step)

function cell(results, name) {
  const steps = results.clicks.filter((step) => step.name === name && step.roundTrip === roundTrip && !step.failed)
  const numbers = steps.map(read).filter((value) => typeof value === "number")

  if (numbers.length === 0) return "–"

  const loading = steps.filter((step) => step.loading !== null).length
  const mark = values.field === "content" && loading > 0 ? " L" : ""

  return numbers.length === 1
    ? `${Math.round(numbers[0])}${mark}`
    : `${Math.round(median(numbers))} (${Math.round(Math.min(...numbers))})${mark}`
}

const names = [...new Set(sets.flatMap((set) => set.results.clicks.map((step) => step.name)))].filter((name) =>
  wanted.test(name),
)

console.log(
  `Field \`${values.field}\`, round trip ${roundTrip} ms. Median of the runs (fastest run). L: "Loading…" was shown.\n`,
)
console.log(`| Click | ${sets.map((set) => set.label).join(" | ")} |`)
console.log(`| --- | ${sets.map(() => "---:").join(" | ")} |`)

for (const name of names) console.log(`| ${name} | ${sets.map((set) => cell(set.results, name)).join(" | ")} |`)
