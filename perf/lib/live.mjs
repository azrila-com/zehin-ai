import { chatOf, panelOf } from "./clicks.mjs"
import { openApi, openSession } from "./session.mjs"

const wait = (time) => new Promise((resolve) => setTimeout(resolve, time))

// Shows what the open page does when the server announces a change, when the window gets
// the focus again and when the connection was lost. Chat and the longest thread are open.
// No step of a provider starts: the events come from calls that wake nothing.
export async function live({ target, facts, roundTrip }) {
  const home = facts.first
  const [long] = facts.threads
  const idle = facts.threads.find((thread) => thread.status === "idle" && thread !== long)
  const resolved = facts.threads.find((thread) => thread.status === "resolved")
  const spec = { all: [...chatOf(home).all, ...panelOf(long).all] }
  const session = await openSession({ target, roundTrip, names: facts.names, boot: spec })
  const api = await openApi(target)
  const { data: context } = await api.get(`/api/projects/${home.id}/context`)
  const entries = []

  await session.load("load", `/projects/${home.id}?thread=${long.id}`)

  async function watch(name, note, act, { hold = 0 } = {}) {
    const since = await session.now()
    const before = session.delay.bytes.down

    await act()
    await wait(Math.max(hold, roundTrip + 300))

    const data = await session.settle(since)
    const last = Math.max(
      since,
      ...data.calls.map((call) => call.end ?? since),
      ...data.tasks.map((task) => task.start + task.duration),
    )

    entries.push({
      name,
      note,
      roundTrip,
      requests: data.calls.length,
      cancelled: data.calls.filter((call) => call.status === "aborted").length,
      bytes: data.resources.reduce((sum, resource) => sum + resource.transferred, 0),
      wire: session.delay.bytes.down - before,
      quiet: last - since,
      blocked: data.tasks.reduce((sum, task) => sum + Math.min(task.duration, task.start + task.duration - since), 0),
      events: data.streams.flatMap((stream) => stream.events.map((event) => event.data)),
      opens: data.streams.reduce((sum, stream) => sum + stream.opens.length, 0),
      calls: data.calls.map((call) => ({
        ...call,
        start: call.start - since,
        end: call.end === null ? null : call.end - since,
      })),
    })
  }

  const reopen = (thread) => api.send("POST", `/api/projects/${home.id}/threads/${thread.id}/reopen`)

  await watch("Nothing happens for 10 seconds", "The cost of the open event stream alone.", () => {}, { hold: 10000 })

  await watch(
    "A thread of the project changed its state, the data of the open views stays the same",
    "The same two events as at the start and at the end of every step of a thread: `/threads` and `/chat` of the project.",
    () => reopen(idle),
  )

  if (resolved) {
    await watch(
      "A thread of the project changed its state, and the change shows in Chat",
      "A resolved thread is reopened, so the answer of Chat differs and Chat renders again.",
      () => reopen(resolved),
    )
  }

  await watch(
    "Something of the project changed (goal, note, request, connection)",
    "One event that names the project itself, so it matches every query of the project.",
    () => api.send("PUT", `/api/projects/${home.id}/goal`, { body: context.goal }),
  )

  await watch("The window gets the focus again", "TanStack Query fetches every query on screen again.", () =>
    session.page.evaluate(() => window.dispatchEvent(new Event("visibilitychange"))),
  )

  await watch(
    "The connection was lost and came back",
    "Every connection is cut. The event stream connects again by itself, and the page then fetches every query on screen again.",
    () => session.delay.drop(),
    { hold: 8000 },
  )

  await watch(
    "20 events in 5 seconds, like a step that calls tools",
    "Every event starts the requests again and cancels the ones that are still open.",
    async () => {
      for (let count = 0; count < 20; count++) {
        await reopen(idle)
        await wait(250)
      }
    },
  )

  await api.close()
  await session.close()

  return entries
}
