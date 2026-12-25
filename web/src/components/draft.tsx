import { createContext, type ReactNode, use, useEffect, useRef, useState } from "react"
import type { Message } from "../api"

export type Quoted = { id: string; message: string; text: string; note: string; range: Range }

export type Target = { message: string; text: string; range: Range; quote?: Quoted }

type Draft = {
  reply: Message | null
  quotes: Quoted[]
  target: Target | null
  setReply: (message: Message | null) => void
  open: (quote: Quoted) => void
  close: () => void
  addQuote: (target: Target, note: string) => void
  editQuote: (id: string, note: string) => void
  removeQuote: (id: string) => void
  clear: () => void
}

const Context = createContext<Draft | null>(null)

const marks = "highlights" in CSS ? new Highlight() : null
if (marks) CSS.highlights.set("quote", marks)

export function DraftProvider({ children }: { children: ReactNode }) {
  const [reply, setReply] = useState<Message | null>(null)
  const [quotes, setQuotes] = useState<Quoted[]>([])
  const [target, setTarget] = useState<Target | null>(null)
  const messages = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const ranges = [...quotes.map((quote) => quote.range), ...(target ? [target.range] : [])]
    for (const range of ranges) marks?.add(range)

    return () => {
      for (const range of ranges) marks?.delete(range)
    }
  }, [quotes, target])

  useEffect(() => {
    const element = messages.current as HTMLDivElement

    function select() {
      setTimeout(() => {
        const selection = document.getSelection()
        const text = selection?.toString().trim()
        const message = messageAt(selection?.anchorNode)

        if (selection && text && message && message === messageAt(selection.focusNode)) {
          setTarget({ message, text, range: selection.getRangeAt(0).cloneRange() })
        }
      })
    }

    function point(event: MouseEvent) {
      if (!messageAt(event.target as Node) || !document.getSelection()?.isCollapsed) return

      const quote = quotes.find((candidate) =>
        [...candidate.range.getClientRects()].some(
          (box) =>
            event.clientX >= box.left &&
            event.clientX <= box.right &&
            event.clientY >= box.top &&
            event.clientY <= box.bottom,
        ),
      )
      if (quote) setTarget({ ...quote, quote })
    }

    element.addEventListener("pointerup", select)
    element.addEventListener("click", point)

    return () => {
      element.removeEventListener("pointerup", select)
      element.removeEventListener("click", point)
    }
  }, [quotes])

  const draft: Draft = {
    reply,
    quotes,
    target,
    setReply,
    open: (quote) => {
      quote.range.startContainer.parentElement?.scrollIntoView({ block: "center", behavior: "smooth" })
      setTarget({ ...quote, quote })
    },
    close: () => setTarget(null),
    addQuote: ({ message, text, range }, note) =>
      setQuotes((old) => [...old, { id: crypto.randomUUID(), message, text, note, range }]),
    editQuote: (id, note) => setQuotes((old) => old.map((quote) => (quote.id === id ? { ...quote, note } : quote))),
    removeQuote: (id) => setQuotes((old) => old.filter((quote) => quote.id !== id)),
    clear: () => {
      setReply(null)
      setQuotes([])
    },
  }

  return (
    <Context value={draft}>
      <div ref={messages} className="contents">
        {children}
      </div>
    </Context>
  )
}

export function useDraft() {
  return use(Context) as Draft
}

function messageAt(node: Node | null | undefined) {
  const element = node instanceof Element ? node : node?.parentElement

  return element?.closest<HTMLElement>("[data-message]")?.dataset.message
}
