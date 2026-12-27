#!/usr/bin/env node
// Prints which Copy buttons show their shortcut hint while the modifier key is held, in
// six situations. Run it against two builds and compare the lines: a change of the style
// rules of the hints (`ui/src/styles.css`) must leave every line as it was.
//
//   node perf/hints.mjs [--target https://localhost:8443]

import { parseArgs } from "node:util"
import { chatOf, panelOf, places } from "./lib/clicks.mjs"
import { discover } from "./lib/facts.mjs"
import { openSession } from "./lib/session.mjs"

const { values } = parseArgs({
  options: { target: { type: "string", default: process.env.PERF_TARGET ?? "https://localhost:8443" } },
})

const facts = await discover(values.target)
const session = await openSession({ target: values.target, names: facts.names, boot: chatOf(facts.first) })
const { page } = session
const at = places(session, facts)
const settle = () => page.evaluate(() => window.__perf.idle(500, 45000))

await session.load("Load the app", "/")
await settle()

// 1: the hint is open, 0: closed, none: there is no such button.
const read = () =>
  page.evaluate(() => {
    const open = (button) =>
      button ? getComputedStyle(button, "::after").getPropertyValue("--open").trim() || "0" : "none"
    const copy = (message) => message?.querySelector('footer [data-action="copy"]')
    const inChat = [...document.querySelectorAll("main [data-message]")].filter(
      (message) => !message.closest("[data-thread]"),
    )
    const hovered = document.querySelector("[data-message]:hover")
    const latest = inChat.find((message) => message.hasAttribute("data-latest"))
    const other = inChat.find((message) => message !== hovered && message !== latest && copy(message))

    return {
      keyHeld: document.documentElement.hasAttribute("data-hints"),
      underPointer: open(copy(hovered)),
      latestOfChat: open(copy(latest)),
      anotherMessage: open(copy(other)),
      latestOfThread: open(copy(document.querySelector("[data-thread] [data-latest]"))),
      openOnThePage: [...document.querySelectorAll("[data-hint]")].filter((button) => open(button) === "1").length,
    }
  })

async function held(situation) {
  await page.keyboard.down("Control")
  await page.waitForTimeout(600)

  const seen = await read()

  await page.keyboard.up("Control")
  await page.waitForTimeout(100)
  console.log(`${situation}: ${JSON.stringify(seen)}`)
}

const away = () => page.mouse.move(5, 5)
const messages = page.locator("main section [data-message]")
const count = await messages.count()
const [long] = facts.threads

await away()
await held("1 pointer away from the messages")
await messages.nth(count - 4).hover()
await held("2 pointer on an older message")
await messages.nth(count - 1).hover()
await held("3 pointer on the latest message")

const code = page.locator("main [data-code]").last()

if (await code.count()) {
  await code.scrollIntoViewIfNeeded()
  await code.hover()
  await held("4 pointer on a code block")
}

await away()

const watching = page.evaluate((wanted) => window.__perf.watch(wanted), { ...panelOf(long), fromClick: true })

await at.inList(long).click()
await watching
await settle()
await away()
await held("5 a thread is open, pointer away")
await page.locator("main aside [data-message]").last().hover()
await held("6 pointer on the latest message of the thread")

await session.close()
