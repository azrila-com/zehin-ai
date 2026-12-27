import { useEffect, useSyncExternalStore } from "react"
import type { Draft } from "./api"

type Entry = Draft & { key: string; text: string; saving: number; timer?: number }

const pause = 1000

const entries = new Map<string, Entry>()
const readers = new EventTarget()

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState !== "hidden") return

  for (const entry of entries.values()) save(entry, true)
})

export function useDraftText(draft: Draft) {
  const entry = find(draft)

  const text = useSyncExternalStore(
    (changed) => {
      readers.addEventListener(entry.key, changed)
      return () => readers.removeEventListener(entry.key, changed)
    },
    () => entry.text,
  )

  useEffect(() => offer(draft), [draft])
  useEffect(() => () => void save(entry), [entry])

  return [text, (next: string) => write(entry, next)] as const
}

export function offer(draft: Draft) {
  const entry = find(draft)
  if (draft.revision <= entry.revision) return

  const unsaved = entry.text !== entry.body || typing(entry)

  entry.body = draft.body
  entry.revision = draft.revision

  if (!unsaved) show(entry, draft.body)
}

function find(draft: Draft) {
  const key = `${draft.project}/${draft.thread ?? ""}`
  let entry = entries.get(key)

  if (!entry) {
    entry = { ...draft, key, text: draft.body, saving: 0 }
    entries.set(key, entry)
  }

  return entry
}

function typing(entry: Entry) {
  return entry.timer !== undefined || entry.saving > 0
}

function show(entry: Entry, text: string) {
  entry.text = text
  readers.dispatchEvent(new Event(entry.key))
}

function write(entry: Entry, text: string) {
  if (text === entry.text) return

  show(entry, text)

  if (text) {
    clearTimeout(entry.timer)
    entry.timer = window.setTimeout(() => save(entry), pause)
  } else {
    save(entry)
  }
}

async function save(entry: Entry, leaving = false) {
  if (!leaving) {
    clearTimeout(entry.timer)
    entry.timer = undefined

    if (entry.saving) {
      entry.timer = window.setTimeout(() => save(entry), pause)
      return
    }
  }
  if (entry.text === entry.body && !entry.saving) return

  const text = entry.text
  entry.saving++

  const saved = await fetch(`/api/projects/${entry.project}/draft`, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ thread: entry.thread ?? undefined, body: text }),
    keepalive: leaving,
  })
    .then((response) => (response.ok ? (response.json() as Promise<Pick<Draft, "revision">>) : undefined))
    .catch(() => undefined)

  entry.saving--
  if (!saved) return

  if (saved.revision > entry.revision) {
    entry.body = text
    entry.revision = saved.revision
  } else if (text === entry.text && !typing(entry)) {
    show(entry, entry.body)
  }
}
