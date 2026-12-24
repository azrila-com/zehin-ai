import { useQueryClient } from "@tanstack/react-query"
import { useSearch } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Input } from "@zehin/ui/input"
import { MentionInput } from "@zehin/ui/mention-input"
import { useShortcut } from "@zehin/ui/shortcuts"
import { Tooltip } from "@zehin/ui/tooltip"
import { ArrowUp, Paperclip, Square, X } from "lucide-react"
import { type ClipboardEvent, type DragEvent, type ReactNode, useRef, useState } from "react"
import { api, type Chat, chat, type Mention, type Message, messageOf, type ThreadView, threadOf } from "../api"
import { useCommand } from "../commands"
import { upload } from "../upload"
import { useDraft } from "./draft"

type Props = {
  project: string
  thread?: string
  running: boolean
  placeholder: string
  children?: ReactNode
}

const kinds: Record<Mention["kind"], string> = {
  connector: "Connector",
  item: "Item",
  thread: "Thread",
  file: "File",
  folder: "Folder",
}

export function Composer({ project, thread, running, placeholder, children }: Props) {
  const queryClient = useQueryClient()
  const draft = useDraft()
  const field = useRef<HTMLTextAreaElement>(null)
  const picker = useRef<HTMLInputElement>(null)
  const offered = useRef(new Map<string, Mention>())
  const { thread: open } = useSearch({ from: "/_app/projects/$project/" })
  const current = thread === open

  const [body, setBody] = useState("")
  const [files, setFiles] = useState<File[]>([])
  const [mentions, setMentions] = useState<Mention[]>([])
  const [problem, setProblem] = useState("")
  const [dragging, setDragging] = useState(false)

  const send = api.useMutation("put", "/api/projects/{project}/messages/{message}", {
    onError: (error) => setProblem(messageOf(error)),
  })
  const stopChat = api.useMutation("post", "/api/projects/{project}/stop")
  const stopThread = api.useMutation("post", "/api/projects/{project}/threads/{thread}/stop")

  useShortcut(current ? "c" : null, () => field.current?.focus())
  useCommand(current && running ? "Stop the step" : null, stop, "mod+.")

  async function search(query: string, { signal }: { signal: AbortSignal }) {
    const response = await fetch(`/api/projects/${project}/mentions?search=${encodeURIComponent(query)}`, { signal })
    const found = (await response.json()) as Mention[]

    return found.map((mention) => {
      const value = `${mention.kind}:${mention.id}`
      offered.current.set(value, mention)

      return { value, label: mention.label, keywords: [kinds[mention.kind]] }
    })
  }

  function attach(added: Iterable<File>) {
    setFiles((old) => [...old, ...added])
  }

  function paste(event: ClipboardEvent) {
    if (event.clipboardData.files.length === 0) return

    event.preventDefault()
    attach(event.clipboardData.files)
  }

  function drop(event: DragEvent) {
    event.preventDefault()
    setDragging(false)
    attach(event.dataTransfer.files)
  }

  async function submit() {
    const text = body.trim()
    if (!text && files.length === 0) return

    const id = crypto.randomUUID()
    const sent = {
      body: text || files.map((file) => file.name).join(", "),
      thread,
      replyTo: draft.reply?.id,
      quotes: draft.quotes.map(({ message, text, note }) => ({ message, text, note })),
      mentions: mentions.filter((mention) => text.includes(`@${mention.label}`)),
    }

    setProblem("")

    const refused = (await Promise.all(files.map((file) => upload(project, file, { message: id, thread })))).find(
      Boolean,
    )
    if (refused) return setProblem(refused)

    show({
      ...sent,
      id,
      seq: Number.MAX_SAFE_INTEGER,
      thread: thread ?? null,
      author: "owner",
      replyTo: sent.replyTo ?? null,
      files: [],
      queued: true,
      at: new Date().toISOString(),
    })
    send.mutate({ params: { path: { project, message: id } }, body: sent })

    setBody("")
    setFiles([])
    setMentions([])
    draft.clear()
  }

  function show(message: Message) {
    if (thread) {
      queryClient.setQueryData<ThreadView>(
        threadOf(project, thread).queryKey,
        (old) => old && { ...old, messages: [...old.messages, message] },
      )
      return
    }

    queryClient.setQueryData<Chat>(
      chat(project).queryKey,
      (old) => old && { ...old, messages: [...old.messages, message] },
    )
  }

  function stop() {
    if (thread) return stopThread.mutate({ params: { path: { project, thread } } })

    stopChat.mutate({ params: { path: { project } } })
  }

  const stopButton = (
    <Tooltip text="Stop the step" shortcut={current ? "mod+." : undefined}>
      <Button size="icon" aria-label="Stop the step" onClick={stop}>
        <Square aria-hidden="true" />
      </Button>
    </Tooltip>
  )

  return (
    <form
      className={`mx-auto flex w-full max-w-3xl flex-col gap-2 p-4 pt-0 ${dragging ? "outline-2 outline-accent outline-dashed" : ""}`}
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
      onDragOver={(event) => {
        event.preventDefault()
        setDragging(true)
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={drop}
    >
      {draft.reply && <Chip label="Reply to" text={draft.reply.body} onRemove={() => draft.setReply(null)} />}

      {draft.quotes.map((quote) => (
        <div key={quote.id} className="flex flex-col gap-1">
          <Chip label="Quote" text={quote.text} onRemove={() => draft.removeQuote(quote.id)} />
          <Input
            aria-label="Note for this quote"
            placeholder="Your note for this part"
            value={quote.note}
            onChange={(event) => draft.editQuote(quote.id, event.currentTarget.value)}
          />
        </div>
      ))}

      {files.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {files.map((file, index) => (
            <li key={`${file.name}-${index}`}>
              <Chip text={file.name} onRemove={() => setFiles(files.filter((_, other) => other !== index))} />
            </li>
          ))}
        </ul>
      )}

      {problem && <p className="text-danger">{problem}</p>}

      <MentionInput
        ref={field}
        autoResize
        rows={1}
        aria-label={placeholder}
        placeholder={placeholder}
        submitShortcut="enter"
        value={body}
        onValueChange={(value) => setBody(value)}
        onSubmit={submit}
        onPaste={paste}
        search={search}
        onMention={(value) => {
          const mention = offered.current.get(value)
          if (mention) setMentions((old) => [...old, mention])
        }}
      />

      <div className="flex items-center gap-1">
        <input
          ref={picker}
          type="file"
          multiple
          hidden
          onChange={(event) => {
            attach(event.currentTarget.files ?? [])
            event.currentTarget.value = ""
          }}
        />
        <Tooltip text="Attach files">
          <Button variant="ghost" size="icon" aria-label="Attach files" onClick={() => picker.current?.click()}>
            <Paperclip aria-hidden="true" />
          </Button>
        </Tooltip>

        {children}

        <div className="ml-auto flex items-center gap-1.5">
          {running && !thread && stopButton}
          {running && thread ? (
            stopButton
          ) : (
            <Button type="submit" variant="primary" size="icon" aria-label="Send">
              <ArrowUp aria-hidden="true" />
            </Button>
          )}
        </div>
      </div>
    </form>
  )
}

function Chip({ label, text, onRemove }: { label?: string; text: string; onRemove: () => void }) {
  return (
    <p className="flex max-w-full items-center gap-1.5 rounded-md border border-line bg-surface py-0.5 pr-0.5 pl-2 text-xs">
      {label && <span className="shrink-0 font-medium">{label}</span>}
      <span className="truncate text-muted">{text}</span>
      <Button variant="ghost" size="icon" aria-label="Remove" className="ml-auto size-6" onClick={onRemove}>
        <X aria-hidden="true" />
      </Button>
    </p>
  )
}
