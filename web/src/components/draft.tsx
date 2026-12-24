import { createContext, type ReactNode, use, useEffect, useState } from "react"
import type { Message } from "../api"

export type Quoted = { id: string; message: string; text: string; note: string }

type Selected = { message: string; text: string }

type Draft = {
  reply: Message | null
  quotes: Quoted[]
  selected: Selected | null
  setReply: (message: Message | null) => void
  addQuote: (message: Message, text: string) => void
  editQuote: (id: string, note: string) => void
  removeQuote: (id: string) => void
  clear: () => void
}

const Context = createContext<Draft | null>(null)

export function DraftProvider({ children }: { children: ReactNode }) {
  const [reply, setReply] = useState<Message | null>(null)
  const [quotes, setQuotes] = useState<Quoted[]>([])
  const [selected, setSelected] = useState<Selected | null>(null)

  useEffect(() => {
    function read() {
      const selection = document.getSelection()
      const text = selection?.toString().trim()
      const from = messageAt(selection?.anchorNode)

      setSelected(text && from && from === messageAt(selection?.focusNode) ? { message: from, text } : null)
    }

    document.addEventListener("selectionchange", read)
    return () => document.removeEventListener("selectionchange", read)
  }, [])

  const draft: Draft = {
    reply,
    quotes,
    selected,
    setReply,
    addQuote: (message, text) =>
      setQuotes((old) => [...old, { id: crypto.randomUUID(), message: message.id, text, note: "" }]),
    editQuote: (id, note) => setQuotes((old) => old.map((quote) => (quote.id === id ? { ...quote, note } : quote))),
    removeQuote: (id) => setQuotes((old) => old.filter((quote) => quote.id !== id)),
    clear: () => {
      setReply(null)
      setQuotes([])
    },
  }

  return <Context value={draft}>{children}</Context>
}

export function useDraft() {
  return use(Context) as Draft
}

function messageAt(node: Node | null | undefined) {
  const element = node instanceof Element ? node : node?.parentElement

  return element?.closest<HTMLElement>("[data-message]")?.dataset.message
}
