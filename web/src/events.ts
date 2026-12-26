import { type QueryClient, type QueryKey, useQueryClient } from "@tanstack/react-query"
import { useEffect, useSyncExternalStore } from "react"
import type { Draft } from "./api"
import { offer } from "./drafts"

type Init = { params?: { path?: Record<string, string> } } | undefined
type Output = { step: string; text: string; reset: boolean }
type Alert = { title: string; body: string; link: string }

export const inDesktopApp = "isTauri" in window

const written = new Map<string, string>()
const readers = new EventTarget()

export function listen(queryClient: QueryClient) {
  const source = new EventSource("/api/events")
  let opened = false

  source.addEventListener("open", () => {
    if (opened) queryClient.invalidateQueries()
    opened = true
  })

  source.addEventListener("changed", (event) => {
    const { resource } = JSON.parse(event.data) as { resource: string }

    queryClient.invalidateQueries({ predicate: (query) => resourceOf(query.queryKey).startsWith(resource) })
  })

  source.addEventListener("output", (event) => {
    const { step, text, reset } = JSON.parse(event.data) as Output

    written.set(step, reset ? "" : (written.get(step) ?? "") + text)
    readers.dispatchEvent(new Event(step))
  })

  source.addEventListener("draft", (event) => offer(JSON.parse(event.data) as Draft))

  source.addEventListener("alert", (event) => {
    if (!inDesktopApp) return

    const alert = JSON.parse(event.data) as Alert

    sessionStorage.setItem("alert", alert.link)
    new Notification(alert.title, { body: alert.body })
  })

  return () => source.close()
}

export function useWritten(step: string, start: string) {
  if (!written.has(step)) written.set(step, start)

  return useSyncExternalStore(
    (changed) => {
      readers.addEventListener(step, changed)
      return () => readers.removeEventListener(step, changed)
    },
    () => written.get(step) ?? "",
  )
}

function resourceOf(key: QueryKey) {
  const [, template, init] = key as [string, string | undefined, Init]
  const values = init?.params?.path ?? {}

  return (template ?? "").replace(/\{(\w+)\}/g, (_, name: string) => values[name] ?? "")
}

export function useEvents() {
  const queryClient = useQueryClient()

  useEffect(() => listen(queryClient), [queryClient])
}
