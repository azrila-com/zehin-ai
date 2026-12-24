import { useShortcut } from "@zehin/ui/shortcuts"
import { useEffect } from "react"

type Command = { label: string; keys?: string; run: () => void }

const registered = new Map<string, Command>()

export function useCommand(label: string | null, run: () => void, keys?: string) {
  useShortcut(label && keys, run)

  useEffect(() => {
    if (!label) return

    registered.set(label, { label, keys, run })

    return () => {
      registered.delete(label)
    }
  })
}

export function commands() {
  return [...registered.values()].sort((a, b) => a.label.localeCompare(b.label))
}
