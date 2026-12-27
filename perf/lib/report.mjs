// Writes the Markdown summary of the measurement. Every number is the median of the runs.
// The table of the times also shows the fastest run in brackets.

function median(values) {
  const sorted = values.filter((value) => value !== null && value !== undefined).sort((a, b) => a - b)

  if (sorted.length === 0) return null

  const middle = Math.floor(sorted.length / 2)

  return sorted.length % 2 === 1 ? sorted[middle] : (sorted[middle - 1] + sorted[middle]) / 2
}

const ms = (value) => (value === null ? "–" : `${Math.round(value)}`)

function size(bytes) {
  if (bytes === null) return "–"
  if (bytes >= 1_000_000) return `${(bytes / 1_000_000).toFixed(1)} MB`
  if (bytes >= 1000) return `${Math.round(bytes / 1000)} kB`

  return `${Math.round(bytes)} B`
}

const table = (head, rows) =>
  [
    `| ${head.join(" | ")} |`,
    `| ${head.map((_, index) => (index === 0 ? "---" : "---:")).join(" | ")} |`,
    ...rows.map((row) => `| ${row.join(" | ")} |`),
  ].join("\n")

function grouped(steps, key) {
  const groups = new Map()

  for (const step of steps) {
    const name = key(step)

    if (!groups.has(name)) groups.set(name, [])
    groups.get(name).push(step)
  }

  return groups
}

const mid = (steps, read) => median(steps.filter((step) => !step.failed).map(read))
const least = (steps, read) => Math.min(...steps.filter((step) => !step.failed).map(read))
const both = (steps, read) =>
  steps.filter((step) => !step.failed).length > 1
    ? `${ms(mid(steps, read))} (${ms(least(steps, read))})`
    : ms(mid(steps, read))
const total = (step, kind) => step.bytes[kind].before + step.bytes[kind].after

function clicks(results) {
  const roundTrips = [...new Set(results.clicks.map((step) => step.roundTrip))].sort((a, b) => a - b)
  const names = [...grouped(results.clicks, (step) => step.name).keys()]
  const of = (name, roundTrip) => results.clicks.filter((step) => step.name === name && step.roundTrip === roundTrip)
  const out = []

  out.push("## Clicks: time to the content on screen\n")
  out.push(
    "Milliseconds from the click (for a page load: from the start of the navigation) to the frame that shows the content, per added round trip. Median of the runs, the fastest run in brackets.\n",
  )
  out.push(
    table(
      [
        "Click",
        ...roundTrips.map((roundTrip) => `${roundTrip} ms`),
        ...roundTrips.map((roundTrip) => `"Loading…" at ${roundTrip} ms`),
      ],
      names.map((name) => [
        name,
        ...roundTrips.map((roundTrip) => both(of(name, roundTrip), (step) => step.content)),
        ...roundTrips.map((roundTrip) => {
          const steps = of(name, roundTrip).filter((step) => !step.failed)
          const shown = steps.filter((step) => step.loading !== null)

          return shown.length === 0
            ? "no"
            : `${ms(median(shown.map((step) => step.loadingFor)))} ms (${shown.length} of ${steps.length} runs)`
        }),
      ]),
    ),
  )

  // How busy the machine was. A high pressure or a slow piece of work means that the times are too long.
  const waited = results.clicks.map((step) => step.waiting).filter((value) => typeof value === "number")
  const work = results.clicks.flatMap((step) => step.machine ?? []).map((entry) => entry.work)

  if (waited.length > 0) {
    out.push(
      `\nMachine during the clicks: for ${ms(median(waited))}% of the time a task waited for a processor (median of the steps, highest ${ms(Math.max(...waited))}%).${
        work.length > 0
          ? ` The fixed piece of work in the page took ${Math.min(...work)} to ${Math.max(...work)} ms.`
          : ""
      }`,
    )
  }

  for (const roundTrip of roundTrips) {
    out.push(`\n### Details with a round trip of ${roundTrip} ms\n`)
    out.push(
      "First change: the first change of the page after the click. After the data: from the end of the last request that the content waited for to the content on screen. Chain: the longest row of requests in which one starts after another ended. Blocked: the long tasks of the main thread before the content.\n",
    )
    out.push(
      table(
        [
          "Click",
          "First change",
          "Content",
          "After the data",
          "API requests before the content / all",
          "Chain",
          "API bytes before the content / all",
          "Pictures",
          "Code",
          "On the wire",
          "Blocked",
          "Runs",
        ],
        names.map((name) => {
          const steps = of(name, roundTrip)
          const read = (pick) => mid(steps, pick)

          return [
            name,
            ms(read((step) => step.change)),
            ms(read((step) => step.content)),
            ms(read((step) => step.afterData)),
            `${ms(read((step) => step.requests.before))} / ${ms(read((step) => step.requests.all))}`,
            ms(read((step) => step.chain)),
            `${size(read((step) => step.bytes.api.before))} / ${size(read((step) => total(step, "api")))}`,
            size(read((step) => total(step, "pictures"))),
            size(read((step) => total(step, "code"))),
            size(read((step) => step.wire.down)),
            ms(read((step) => step.blocked)),
            `${steps.filter((step) => !step.failed).length}${steps.some((step) => step.failed) ? ` (+${steps.filter((step) => step.failed).length} failed)` : ""}`,
          ]
        }),
      ),
    )
  }

  const shown = roundTrips.includes(100) ? 100 : roundTrips[0]

  out.push(`\n### Requests of each click (first run, round trip ${shown} ms)\n`)
  out.push(
    "Start and end in milliseconds from the click. A star marks a request that started after the content was on screen.\n",
  )

  for (const name of names) {
    const [step] = of(name, shown).filter((entry) => !entry.failed)

    if (!step) continue

    out.push(`- **${name}** (content at ${ms(step.content)} ms)`)

    for (const call of step.calls) {
      out.push(
        `  - ${call.before ? "" : "* "}\`${call.method} ${call.path}\` ${ms(call.start)} → ${call.end === null ? "open" : ms(call.end)}${call.status === "aborted" ? " (cancelled)" : ""}`,
      )
    }

    if (step.calls.length === 0) out.push("  - no request")
  }

  return out.join("\n")
}

function scaling(results) {
  const out = ["\n## Size of a conversation against the time to show it (no added delay)\n"]

  out.push('"Again" has the data in the cache, so it is the time that the browser needs for the rendering alone.\n')

  const heads = { thread: "Thread", chat: "Chat of project", tab: "Context tab beside the Chat of project" }

  for (const view of Object.keys(heads)) {
    const steps = results.scaling.filter((step) => step.view === view)
    const titles = [...grouped(steps, (step) => step.title).keys()]

    out.push(
      table(
        [heads[view], "Messages", "Steps", "JSON", "First time", "Again", "Blocked (again)", "Elements on the page"],
        titles.map((title) => {
          const of = (visit) => steps.filter((step) => step.title === title && step.visit === visit)
          const [any] = steps.filter((step) => step.title === title)

          return [
            title,
            any.messages,
            any.steps,
            size(any.json),
            ms(mid(of("first"), (step) => step.content)),
            ms(mid(of("again"), (step) => step.content)),
            ms(mid(of("again"), (step) => step.blocked)),
            ms(mid(of("again"), (step) => step.nodes)),
          ]
        }),
      ),
    )
    out.push("")
  }

  return out.join("\n")
}

function live(results) {
  const out = ["\n## Live updates\n"]

  out.push("What the open page does after one event of the server, with Chat and the longest thread open.\n")
  out.push(
    table(
      ["Event", "Round trip", "Requests", "Cancelled", "API bytes", "On the wire", "Until quiet", "Blocked"],
      results.live.map((entry) => [
        entry.name,
        `${entry.roundTrip} ms`,
        entry.requests,
        entry.cancelled,
        size(entry.bytes),
        size(entry.wire),
        `${ms(entry.quiet)} ms`,
        `${ms(entry.blocked)} ms`,
      ]),
    ),
  )

  for (const entry of results.live) {
    out.push(`\n- **${entry.name}** (${entry.roundTrip} ms): ${entry.note ?? ""}`)

    for (const call of entry.calls)
      out.push(
        `  - \`${call.method} ${call.path}\` ${ms(call.start)} → ${call.end === null ? "open" : ms(call.end)}${call.status === "aborted" ? " (cancelled)" : ""}`,
      )
  }

  return out.join("\n")
}

export function report(results) {
  const out = [
    "# Loading measurement\n",
    `Server: ${results.target}. Measured at ${results.at}.${results.megabits ? ` Link limited to ${results.megabits} Mbit/s.` : ""}\n`,
  ]

  out.push("## Test data\n")
  out.push(
    table(
      ["Project", "Messages in Chat", "Steps in Chat", "Threads", "Chat JSON"],
      results.facts.projects.map((project) => [
        project.name,
        project.messages,
        project.steps,
        project.threads,
        size(project.bytes),
      ]),
    ),
  )
  out.push("")
  out.push(
    table(
      ["Thread of the first project", "Messages", "Steps", "JSON"],
      results.facts.threads.map((thread) => [
        `${thread.name}${thread.environment ? " (environment)" : ""}`,
        thread.messages,
        thread.steps,
        size(thread.bytes),
      ]),
    ),
  )
  out.push("")

  if (results.clicks.length > 0) out.push(clicks(results))
  if (results.scaling.length > 0) out.push(scaling(results))
  if (results.live.length > 0) out.push(live(results))

  return `${out.join("\n")}\n`
}
