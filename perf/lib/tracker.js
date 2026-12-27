// Runs in the page before the app starts. It records what the measurement needs:
// the API calls, the long tasks, the event stream, and the moment at which content is on screen.
;(() => {
  if (window.__perf) return

  const tasks = []
  const calls = []
  const streams = []
  let flying = 0
  let clicked = null

  try {
    new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) tasks.push({ start: entry.startTime, duration: entry.duration })
    }).observe({ type: "longtask", buffered: true })
  } catch {}

  performance.setResourceTimingBufferSize(20000)

  const realFetch = window.fetch

  window.fetch = async (...args) => {
    const [target, options] = args
    const address = new URL(typeof target === "string" ? target : target.url, location.href)
    const call = {
      path: address.pathname + address.search,
      method: (options?.method ?? target.method ?? "GET").toUpperCase(),
      start: performance.now(),
      end: null,
      status: null,
    }

    calls.push(call)
    flying++

    try {
      const response = await realFetch(...args)
      call.status = response.status

      return response
    } catch (error) {
      call.status = "aborted"
      throw error
    } finally {
      call.end = performance.now()
      flying--
    }
  }

  const RealSource = window.EventSource

  window.EventSource = class extends RealSource {
    constructor(...args) {
      super(...args)

      const stream = { opens: [], errors: [], events: [] }
      streams.push(stream)

      this.addEventListener("open", () => stream.opens.push(performance.now()))
      this.addEventListener("error", () => stream.errors.push(performance.now()))

      for (const type of ["changed", "output", "alert"]) {
        this.addEventListener(type, (event) => stream.events.push({ at: performance.now(), type, data: event.data }))
      }
    }
  }

  addEventListener(
    "click",
    (event) => {
      clicked = event.timeStamp
    },
    { capture: true },
  )

  function visible(element, inView) {
    const box = element.getBoundingClientRect()
    if (box.width === 0 || box.height === 0) return false

    return !inView || (box.bottom > 0 && box.top < innerHeight && box.right > 0 && box.left < innerWidth)
  }

  const matches = (part, placed) =>
    [...document.querySelectorAll(part.selector)].some(
      (element) =>
        (!part.text || element.textContent.includes(part.text)) && (!placed || visible(element, part.inView)),
    )

  const ready = (spec) => spec.all.every((part) => matches(part, true))

  // The first part of a spec names the view (the name of a thread, the heading of a page).
  const named = (spec) => matches(spec.all[0], true)

  // Every part is in the page, wherever it is: the content was rendered, even when it is not in view yet.
  const present = (spec) => spec.all.every((part) => matches(part, false))

  function loading(records) {
    for (const record of records) {
      if (record.type === "characterData" && record.target.textContent.includes("Loading…")) return true

      for (const node of record.addedNodes ?? []) {
        if (node.textContent?.includes("Loading…")) return true
      }
    }

    return false
  }

  // Resolves after the frame that shows the content which `spec` describes.
  // With `fromClick`, changes before the next click do not count.
  function watch(spec) {
    const result = { click: null, change: null, loading: null, named: null, present: null, ready: null, painted: null }
    let done = false

    clicked = null

    return new Promise((resolve) => {
      const observer = new MutationObserver((records) => {
        if (spec.fromClick && clicked === null) return

        const now = performance.now()
        const app = document.getElementById("root")

        if (result.change === null && app && records.some((record) => app.contains(record.target))) result.change = now
        if (result.loading === null && loading(records)) result.loading = now
      })

      function check() {
        if (done || (spec.fromClick && clicked === null)) return

        if (result.named === null && named(spec)) result.named = performance.now()
        if (result.present === null && present(spec)) result.present = performance.now()
        if (!ready(spec)) return

        done = true
        result.ready = performance.now()
        observer.disconnect()

        // A message arrives after the browser painted the frame of this check.
        const channel = new MessageChannel()

        channel.port1.onmessage = () => {
          result.painted = performance.now()
          result.click = clicked
          resolve(result)
        }
        channel.port2.postMessage(null)
      }

      // The content is looked for once per frame only. The look reads the place of elements,
      // which makes the browser lay the page out. Before a frame it does that anyway, so the
      // measurement adds no work of its own to a long rendering.
      function frame() {
        if (done) return

        check()
        requestAnimationFrame(frame)
      }

      observer.observe(document, { subtree: true, childList: true, characterData: true, attributes: true })
      requestAnimationFrame(frame)
    })
  }

  // Resolves when no request is in flight, no resource arrived for `quiet` ms and the pictures are loaded.
  function idle(quiet = 400, limit = 20000) {
    const started = performance.now()

    return new Promise((resolve) => {
      let count = -1
      let since = performance.now()

      const timer = setInterval(() => {
        const now = performance.now()
        const entries = performance.getEntriesByType("resource").length
        const pictures = [...document.images].every((image) => image.complete)

        if (entries !== count || flying > 0 || !pictures) {
          count = entries
          since = now
        }

        if (now - since >= quiet || now - started >= limit) {
          clearInterval(timer)
          resolve(now - started < limit)
        }
      }, 50)
    })
  }

  // Everything that happened since the time `since`.
  function collect(since) {
    const resources = performance
      .getEntriesByType("resource")
      .filter((entry) => entry.startTime >= since)
      .map((entry) => {
        const address = new URL(entry.name)

        return {
          path: address.pathname + address.search,
          kind: entry.initiatorType,
          protocol: entry.nextHopProtocol,
          start: entry.startTime,
          end: entry.responseEnd,
          transferred: entry.transferSize,
          encoded: entry.encodedBodySize,
          decoded: entry.decodedBodySize,
        }
      })

    return {
      resources,
      calls: calls.filter((call) => call.start >= since).map((call) => ({ ...call })),
      tasks: tasks.filter((task) => task.start + task.duration >= since),
      streams: streams.map((stream) => ({
        opens: stream.opens.filter((at) => at >= since),
        errors: stream.errors.filter((at) => at >= since),
        events: stream.events.filter((event) => event.at >= since),
      })),
      nodes: document.getElementsByTagName("*").length,
    }
  }

  window.__perf = { watch, idle, collect, now: () => performance.now() }

  // A page load has no click. The measurement names the content of the first screen
  // before the page starts, and the watch runs from the start of the navigation. The
  // name comes from the measurement script, or from the storage for a later load.
  let boot = window.__perfBoot

  try {
    boot = JSON.parse(localStorage.getItem("__perfBoot") ?? "null") ?? boot
  } catch {}

  if (boot) window.__perf.boot = watch(boot)
})()
