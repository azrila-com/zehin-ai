import { openSession } from "./session.mjs"

// What must be on screen before a view counts as open.
export const chatOf = (project) => ({
  all: [
    { selector: "main h1", text: project.name },
    { selector: `main [data-message="${project.last}"]`, inView: true },
  ],
})

export const panelOf = (thread) => ({
  all: [
    { selector: "main aside [data-thread] h2", text: thread.name },
    { selector: `main aside [data-message="${thread.last}"]`, inView: true },
  ],
})

export const listed = { all: [{ selector: "[role=tabpanel] a[href*='thread=']" }] }

const heading = (text) => ({ all: [{ selector: "main h2", text }] })
const inbox = { all: [{ selector: "main h1", text: "Inbox" }, { selector: "main [data-request]" }] }

export function places(session, facts) {
  const { page } = session

  return {
    inList: (thread) => page.locator(`[role=tabpanel] a[href*="thread=${thread.id}"]`),
    inChat: (thread) => page.locator(`main > div > div > section a[href*="thread=${thread.id}"]`).last(),
    back: () => page.locator('main aside a[aria-label="Back to the project"]'),
    tab: (name) => page.getByRole("tab", { name, exact: true }),
    project: (project) => page.locator(`#root aside nav a[href="/projects/${project.id}"]`),
    inbox: () => page.locator('#root aside nav a[href="/inbox"]'),
    section: (name) => page.locator("main nav a").filter({ hasText: new RegExp(`^${name}$`) }),
    tasks: { all: [{ selector: "[role=tabpanel] li", text: facts.task }] },
    context: { all: [{ selector: "[role=tabpanel] h3", text: "Project memory" }] },
  }
}

// The clicks of a usual visit, in one browser that starts with an empty cache.
// With `short` it ends after the clicks inside the project: threads, tabs, Inbox and back.
export async function clicks({ target, facts, roundTrip, megabits, shots, short = false }) {
  const session = await openSession({
    target,
    roundTrip,
    megabits,
    shots,
    names: facts.names,
    boot: chatOf(facts.first),
  })
  const { page, step } = session
  const at = places(session, facts)
  const home = facts.first
  const [long, second] = facts.threads
  const small = facts.threads.findLast((thread) => thread.status !== "waiting-on-you")
  const linked = facts.threads.reduce((best, thread) =>
    Math.abs(thread.messages - 80) < Math.abs(best.messages - 80) ? thread : best,
  )
  const heavy = facts.threads.find((thread) => thread.name === "Session expiry bug")
  const rested = facts.threads.find(
    (thread) =>
      ![long, second, small, linked, heavy].includes(thread) && thread.messages >= 30 && thread.messages <= 70,
  )
  const [other] = facts.others

  const back = () => step("Back from a thread to the thread list", at.back(), listed)
  const toChat = () =>
    step(`Back to Chat from another page: ${home.messages} messages, in cache`, at.project(home), chatOf(home))

  await session.load("Load the app with an empty browser cache", "/")

  const machine = [await session.machine()]

  await step(`Thread from the list: ${long.messages} messages, first time`, at.inList(long), panelOf(long))
  await back()
  await step(`Thread from the list: ${long.messages} messages, again`, at.inList(long), panelOf(long))
  await back()
  await step(`Thread from the list: ${small.messages} messages, first time`, at.inList(small), panelOf(small))
  await back()
  await step(`Thread from the list: ${small.messages} messages, again`, at.inList(small), panelOf(small))
  await back()

  await step(`Thread from a link in Chat: ${linked.messages} messages, first time`, at.inChat(linked), panelOf(linked))
  await step(`Switch to another thread: ${second.messages} messages, first time`, at.inChat(second), panelOf(second))
  await step(`Switch to another thread: ${linked.messages} messages, again`, at.inChat(linked), panelOf(linked))
  await step(`Switch to another thread: ${long.messages} messages, again`, at.inChat(long), panelOf(long))
  await back()

  if (heavy) {
    await step(
      `Thread from the list: ${heavy.messages} messages with long steps, first time`,
      at.inList(heavy),
      panelOf(heavy),
    )
    await back()
  }

  // A hand that moves to a name rests on it before the click. Today this starts nothing for a thread.
  await step(
    `Thread from the list after the pointer rested 300 ms on its name: ${rested.messages} messages, first time`,
    at.inList(rested),
    panelOf(rested),
    { rest: 300 },
  )
  await back()

  await step("Tasks tab, first time", at.tab("Tasks"), at.tasks)
  await step("Context tab, first time after a thread was open", at.tab("Context"), at.context)
  await step("Threads tab, again", at.tab("Threads"), listed)
  await step("Tasks tab, again", at.tab("Tasks"), at.tasks)
  await step("Context tab, again", at.tab("Context"), at.context)

  await step("Inbox, first time", at.inbox(), inbox)
  await toChat()

  if (short) {
    machine.push(await session.machine())
    await session.close()

    return session.steps.map((entry) => ({ ...entry, machine }))
  }

  await step(`Another project: ${other.messages} messages, first time`, at.project(other), chatOf(other))
  await toChat()
  await step("Inbox, again", at.inbox(), inbox)
  await toChat()

  await page.locator("#root aside button").filter({ hasText: "localhost" }).click()
  await step("Settings: Providers, first time", page.getByRole("menuitem", { name: "Settings" }), heading("Providers"))

  for (const name of ["Connectors", "Profile", "Devices", "Updates"]) {
    await step(`Settings: ${name}, first time`, at.section(name), heading(name))
  }

  await step("Settings: Providers, again", at.section("Providers"), heading("Providers"))
  await toChat()

  await step(
    "Project settings: Project, first time",
    page.locator('a[aria-label="Project settings"]'),
    heading("Project"),
  )

  for (const name of ["Models", "Connectors", "Environment", "Access", "Notifications"]) {
    await step(`Project settings: ${name}, first time`, at.section(name), heading(name))
  }

  await step("Project settings: Project, again", at.section("Project"), heading("Project"))
  await step(`Back to Chat from another page: ${home.messages} messages, in cache`, at.section("Chat"), chatOf(home))

  machine.push(await session.machine())
  await session.close()

  return session.steps.map((entry) => ({ ...entry, machine }))
}

// The first clicks that the usual visit cannot show, because an earlier click of it
// already fetched their data. Also the page loads with a warm browser cache.
export async function firstVisits({ target, facts, roundTrip, megabits, shots }) {
  const session = await openSession({
    target,
    roundTrip,
    megabits,
    shots,
    names: facts.names,
    boot: chatOf(facts.first),
  })
  const { step } = session
  const at = places(session, facts)
  const home = facts.first
  const [long] = facts.threads
  const [other] = facts.others

  await session.load("Load the app with an empty browser cache", "/")

  await step("Context tab, first time", at.tab("Context"), at.context)
  await step("Tasks tab, first time", at.tab("Tasks"), at.tasks)
  await step(
    `Another project after the pointer rested 300 ms on its name: ${other.messages} messages, first time`,
    at.project(other),
    chatOf(other),
    { rest: 300 },
  )
  await step(`Back to Chat from another page: ${home.messages} messages, in cache`, at.project(home), chatOf(home))

  await session.load(
    `Load the app at the address of a thread: ${long.messages} messages, browser cache warm`,
    `/projects/${home.id}?thread=${long.id}`,
    {
      spec: { all: [...chatOf(home).all, ...panelOf(long).all] },
    },
  )
  await session.load("Load the app again, browser cache warm", `/projects/${home.id}`)

  await session.close()

  return session.steps
}
