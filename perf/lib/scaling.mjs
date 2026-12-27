import { chatOf, listed, panelOf, places } from "./clicks.mjs"
import { openSession } from "./session.mjs"

// Opens every thread of the first project and the Chat of every project twice, without
// added delay. The second visit has its data in the cache, so its time is the time that
// the browser needs to put a conversation of that size on screen.
export async function scaling({ target, facts, shots }) {
  const session = await openSession({ target, shots, names: facts.names, boot: chatOf(facts.first) })
  const { step } = session
  const at = places(session, facts)
  const inbox = { all: [{ selector: "main h1", text: "Inbox" }] }

  await session.load("load", "/")

  for (const thread of facts.threads.toReversed()) {
    const size = {
      view: "thread",
      title: thread.name,
      messages: thread.messages,
      steps: thread.steps,
      json: thread.bytes,
    }

    for (const visit of ["first", "again"]) {
      await step(`thread ${visit}`, at.inList(thread), panelOf(thread), { extra: { ...size, visit } })
      await step("back", at.back(), listed)
    }
  }

  for (const project of [...facts.others.toReversed(), facts.first]) {
    const size = {
      view: "chat",
      title: project.name,
      messages: project.messages,
      steps: project.steps,
      json: project.bytes,
    }

    for (const visit of project === facts.first ? ["again"] : ["first", "again"]) {
      await step(`chat ${visit}`, at.project(project), chatOf(project), { extra: { ...size, visit } })

      // A tab of the side pane changes nothing in Chat. Its time shows what the length of Chat costs on every click.
      if (visit === "again") {
        await step("tab first", at.tab("Context"), at.context, { extra: { ...size, view: "tab", visit: "first" } })
        await step("tab back", at.tab("Threads"), listed)
        await step("tab again", at.tab("Context"), at.context, { extra: { ...size, view: "tab", visit: "again" } })
      }

      await step("away", at.inbox(), inbox)
    }
  }

  await session.close()

  return session.steps.filter((entry) => entry.view)
}
