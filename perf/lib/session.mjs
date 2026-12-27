import { createHash } from "node:crypto"
import { mkdirSync, readFileSync } from "node:fs"
import { dirname, join } from "node:path"
import { connect } from "node:tls"
import { fileURLToPath } from "node:url"
import { chromium, request } from "playwright-core"
import { deviceToken } from "../seed.mjs"
import { createDelay } from "./delay.mjs"

const tracker = join(dirname(fileURLToPath(import.meta.url)), "tracker.js")
const id = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/g

// The server names the cookie after the scheme of its address.
const cookieOf = (target) => (target.startsWith("https") ? "__Host-zehin_session" : "zehin_session")

// How busy the machine is: the share of the last 10 seconds in which a task waited for a
// processor (Linux only), and the time of a fixed piece of work in the page. A run with a
// high share or a slow piece of work measured the machine, not the app.
export function pressure() {
  try {
    return Number(readFileSync("/proc/pressure/cpu", "utf8").match(/some avg10=([\d.]+)/)[1])
  } catch {
    return null
  }
}

function calibrate() {
  const started = performance.now()
  const numbers = new Float64Array(200000)

  for (let round = 0; round < 3; round++) {
    for (let index = 0; index < numbers.length; index++) numbers[index] = Math.sin(index * 1.0001 + round) * 1000
    numbers.sort()
  }

  return performance.now() - started
}

// Waits until the machine is quiet enough to measure, for at most `limit` milliseconds.
export async function calm(share = 10, limit = 180000) {
  const started = Date.now()

  while ((pressure() ?? 0) > share && Date.now() - started < limit)
    await new Promise((resolve) => setTimeout(resolve, 2000))

  return pressure()
}

// A client for the API of the test server that is signed in as the test device.
export async function openApi(target) {
  const client = await request.newContext({
    baseURL: target,
    ignoreHTTPSErrors: true,
    extraHTTPHeaders: { cookie: `${cookieOf(target)}=${deviceToken}`, origin: target },
  })

  return {
    async get(path) {
      const response = await client.get(path)
      if (!response.ok()) throw new Error(`GET ${path} answered ${response.status()}`)

      const body = await response.body()

      return { data: JSON.parse(body), bytes: body.length }
    },
    async send(method, path, data) {
      const response = await client.fetch(path, { method, data })
      if (!response.ok()) throw new Error(`${method} ${path} answered ${response.status()}`)
    },
    close: () => client.dispose(),
  }
}

// The key of the certificate of the test server. Chromium takes a certificate with this
// key as valid. With "ignore the certificate errors" it would keep nothing in its disk
// cache, so a picture would be downloaded again on every visit, unlike with a real certificate.
function keyOf(host, port) {
  return new Promise((resolve, reject) => {
    const socket = connect({ host, port, servername: host, rejectUnauthorized: false }, () => {
      const key = socket.getPeerX509Certificate().publicKey.export({ type: "spki", format: "der" })

      socket.end()
      resolve(createHash("sha256").update(key).digest("base64"))
    })

    socket.on("error", reject)
  })
}

// One browser with an empty cache that reaches the test server through the delay.
// Before every click the measurement waits until the machine is this quiet, for 20 seconds at most.
const quiet = Number(process.env.PERF_QUIET ?? 12)

export async function openSession({ target, roundTrip = 0, megabits = 0, boot, names = new Map(), shots }) {
  const address = new URL(target)
  const delay = await createDelay({ host: address.hostname, port: Number(address.port), roundTrip, megabits })
  const origin = `${address.protocol}//localhost:${delay.port}`
  const secure = address.protocol === "https:"
  const accepted = secure
    ? [`--ignore-certificate-errors-spki-list=${await keyOf(address.hostname, Number(address.port))}`]
    : []
  const browser = await chromium.launch({ args: ["--disable-quic", ...accepted] })
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })

  await context.addCookies([{ name: cookieOf(target), value: deviceToken, url: origin }])
  await context.addInitScript((spec) => {
    window.__perfBoot = spec
  }, boot ?? null)
  await context.addInitScript({ path: tracker })

  const page = await context.newPage()
  const steps = []
  const problems = []

  page.on("pageerror", (error) => problems.push(error.message))

  const label = (path) => path.replace(id, (found) => names.get(found) ?? ":id")

  async function finish(name, seen, since, before, extra) {
    const settled = await page.evaluate(() => window.__perf.idle(500, 45000))
    const data = await page.evaluate((from) => window.__perf.collect(from), since)
    const wire = { down: delay.bytes.down - before.down, up: delay.bytes.up - before.up }
    const step = {
      name,
      roundTrip,
      megabits,
      settled,
      waiting: pressure(),
      ...summarize(seen, data, since, label),
      wire,
      ...extra,
    }

    steps.push(step)

    return step
  }

  async function failed(name, error) {
    if (shots) {
      mkdirSync(shots, { recursive: true })
      await page.screenshot({ path: join(shots, `failed-${steps.length}.png`) }).catch(() => {})
    }

    steps.push({ name, roundTrip, megabits, failed: String(error.message ?? error) })
    console.error(`  ! ${name}: ${error.message ?? error}`)

    return null
  }

  return {
    page,
    origin,
    delay,
    steps,
    problems,

    // Loads an address in a new document and waits for the content that the boot spec names.
    async load(name, path, { spec, reload = false } = {}) {
      await calm(quiet, 20000)

      const before = { ...delay.bytes }

      try {
        if (spec) await page.evaluate((next) => localStorage.setItem("__perfBoot", JSON.stringify(next)), spec)

        if (reload) await page.reload({ waitUntil: "commit" })
        else await page.goto(origin + path, { waitUntil: "commit" })

        const seen = await within(
          60000,
          page.evaluate(() => window.__perf.boot),
        )

        if (spec) await page.evaluate(() => localStorage.removeItem("__perfBoot"))

        return await finish(name, seen, 0, before, { load: true })
      } catch (error) {
        return failed(name, error)
      }
    },

    // Clicks, and waits for the content that `spec` names. With `rest` the pointer first
    // rests on the element for that many milliseconds, like a hand that moves to a link.
    async step(name, target, spec, { rest = 0, extra } = {}) {
      const element = typeof target === "string" ? page.locator(target) : target

      await calm(quiet, 20000)

      const before = { ...delay.bytes }

      try {
        await element.scrollIntoViewIfNeeded()

        const mark = await page.evaluate(() => window.__perf.now())
        const watching = page.evaluate((wanted) => window.__perf.watch(wanted), { ...spec, fromClick: true })

        if (rest > 0) {
          await element.hover()
          await page.waitForTimeout(rest)
        }

        await element.click()

        const seen = await within(60000, watching)

        return await finish(name, seen, rest > 0 ? mark : seen.click - 1, before, { rest, ...extra })
      } catch (error) {
        return failed(name, error)
      }
    },

    // Waits for the page to be quiet, and returns what happened since `since`.
    async settle(since) {
      await page.evaluate(() => window.__perf.idle(500, 45000))

      const data = await page.evaluate((from) => window.__perf.collect(from), since)

      return { ...data, calls: data.calls.map((call) => ({ ...call, path: label(call.path) })) }
    },

    now: () => page.evaluate(() => window.__perf.now()),

    // The speed of the machine at this moment, for the record of the run.
    async machine() {
      const times = []

      for (let count = 0; count < 3; count++) times.push(await page.evaluate(calibrate))

      return { work: Math.round(Math.min(...times)), waiting: pressure() }
    },

    async close() {
      await browser.close()
      await delay.close()
    },
  }
}

function within(limit, promise) {
  let timer

  const late = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error(`no content after ${limit} ms`)), limit)
  })

  return Promise.race([promise, late]).finally(() => clearTimeout(timer))
}

const kinds = {
  pictures: (path) => /^\/api\/projects\/[^/]+\/files\/[^/]+\/content/.test(path),
  api: (path) => path.startsWith("/api/"),
  code: (path) => path.startsWith("/assets/"),
  other: () => true,
}

const kindOf = (path) => Object.keys(kinds).find((kind) => kinds[kind](path))

// Turns what the page recorded into the numbers of one step. Times are in milliseconds
// from the click, or from the start of the navigation for a page load.
export function summarize(seen, data, since, label = (path) => path) {
  const zero = seen.click ?? 0
  const shown = seen.painted
  const round = (value) => Math.round(value * 10) / 10

  const calls = data.calls
    .filter((call) => call.start >= since)
    .map((call) => ({
      path: label(call.path),
      method: call.method,
      start: round(call.start - zero),
      end: call.end === null ? null : round(call.end - zero),
      status: call.status,
      before: call.start <= shown,
    }))

  const bytes = {}

  for (const kind of Object.keys(kinds)) bytes[kind] = { before: 0, after: 0, requests: 0 }

  for (const resource of data.resources) {
    const sum = bytes[kindOf(resource.path)]

    sum.requests++
    sum[resource.end <= shown + 1 ? "before" : "after"] += resource.transferred
  }

  // Requests before the content, and the longest chain in which one starts after another ended.
  const first = calls.filter((call) => call.before).sort((a, b) => a.start - b.start)
  const depths = []

  first.forEach((call, index) => {
    let depth = 1

    for (let earlier = 0; earlier < index; earlier++) {
      if (first[earlier].end !== null && first[earlier].end <= call.start + 1)
        depth = Math.max(depth, depths[earlier] + 1)
    }

    depths.push(depth)
  })

  // The data is there when the last request that the content waited for has ended.
  const arrived = Math.max(
    0,
    ...first.filter((call) => call.end !== null && call.end <= seen.ready - zero).map((call) => call.end),
  )

  let blocked = 0
  let longest = 0

  for (const task of data.tasks) {
    const overlap = Math.min(task.start + task.duration, shown) - Math.max(task.start, zero)

    if (overlap > 0) {
      blocked += overlap
      longest = Math.max(longest, task.duration)
    }
  }

  return {
    change: seen.change === null ? null : round(seen.change - zero),
    loading: seen.loading === null ? null : round(seen.loading - zero),
    loadingFor: seen.loading === null ? 0 : round(seen.ready - seen.loading),
    named: seen.named == null ? null : round(seen.named - zero),
    present: seen.present == null ? null : round(seen.present - zero),
    content: round(shown - zero),
    afterData: round(shown - zero - arrived),
    requests: { before: first.length, all: calls.length },
    chain: Math.max(0, ...depths),
    bytes,
    blocked: round(blocked),
    longest: round(longest),
    nodes: data.nodes,
    calls,
  }
}
