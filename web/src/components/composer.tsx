import {
  IconArrowUp,
  IconCornerUpLeft,
  IconPaperclip,
  IconPlayerStopFilled,
  IconTrash,
  IconX,
} from "@tabler/icons-react"
import { useQueryClient } from "@tanstack/react-query"
import { useSearch } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Input } from "@zehin/ui/input"
import { MentionInput } from "@zehin/ui/mention-input"
import { Popover, PopoverContent } from "@zehin/ui/popover"
import { useShortcut } from "@zehin/ui/shortcuts"
import { Tooltip } from "@zehin/ui/tooltip"
import {
  type ClipboardEvent,
  type DragEvent,
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react"
import {
  api,
  type Chat,
  chat,
  type Draft,
  type Mention,
  type Message,
  messageOf,
  type Quote,
  type ThreadView,
  threadOf,
} from "../api"
import { useCommand } from "../commands"
import { useDraftText } from "../drafts"
import { upload } from "../upload"
import { type Target, useDraft } from "./draft"
import { FileCard, Thumbnail, Viewer } from "./files"

type Props = {
  project: string
  thread?: string
  saved: Draft
  running: boolean
  placeholder: string
  onSend: () => void
  dock?: ReactNode
  children?: ReactNode
}

type Attached = { file: File; address: string }

type Content = { body: string; replyTo?: string; quotes: Quote[]; mentions: Mention[]; files: File[] }

const kinds: Record<Mention["kind"], string> = {
  connector: "Connector",
  item: "Item",
  thread: "Thread",
  file: "File",
  folder: "Folder",
}

export function Composer({ project, thread, saved, running, placeholder, onSend, dock, children }: Props) {
  const queryClient = useQueryClient()
  const draft = useDraft()
  const field = useRef<HTMLTextAreaElement>(null)
  const picker = useRef<HTMLInputElement>(null)
  const offered = useRef(new Map<string, Mention>())
  const { thread: open } = useSearch({ from: "/_app/projects/$project/" })
  const current = thread === open

  const [body, setBody] = useDraftText(saved)
  const [attached, setAttached] = useState<Attached[]>([])
  const [mentions, setMentions] = useState<Mention[]>([])
  const [problem, setProblem] = useState("")
  const [dragging, setDragging] = useState(false)
  const [viewing, setViewing] = useState<number | null>(null)

  const send = api.useMutation("put", "/api/projects/{project}/messages/{message}", {
    onError: (error) => setProblem(messageOf(error)),
  })
  const stopChat = api.useMutation("post", "/api/projects/{project}/stop")
  const stopThread = api.useMutation("post", "/api/projects/{project}/threads/{thread}/stop")

  const pictures = attached
    .filter((item) => item.address)
    .map((item) => ({ name: item.file.name, address: item.address }))

  useShortcut(current ? "c" : null, () => field.current?.focus())
  useCommand(current && running ? "Stop the step" : null, stop, "mod+.")

  useEffect(() => {
    if (draft.reply) field.current?.focus()
  }, [draft.reply])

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
    const items = [...added].map((file) => ({
      file,
      address: file.type.startsWith("image/") ? URL.createObjectURL(file) : "",
    }))

    setAttached((old) => [...old, ...items])
  }

  function detach(item: Attached) {
    URL.revokeObjectURL(item.address)
    setAttached(attached.filter((other) => other !== item))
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

  async function deliver({ files, ...content }: Content) {
    const id = crypto.randomUUID()
    const sent = { ...content, thread }

    setProblem("")

    const refused = (await Promise.all(files.map((file) => upload(project, file, { message: id, thread })))).find(
      Boolean,
    )
    if (refused) {
      setProblem(refused)
      return false
    }

    show({
      ...sent,
      id,
      seq: Number.MAX_SAFE_INTEGER,
      thread: thread ?? null,
      author: "owner",
      replyTo: sent.replyTo ?? null,
      step: null,
      files: [],
      queued: true,
      at: new Date().toISOString(),
    })
    send.mutate({ params: { path: { project, message: id } }, body: sent })

    return true
  }

  async function submit() {
    const text = body.trim()
    if (!text && attached.length === 0 && draft.quotes.length === 0) return

    const delivered = await deliver({
      body: text || attached.map((item) => item.file.name).join(", "),
      replyTo: draft.reply?.id,
      quotes: draft.quotes.map(({ message, text, note }) => ({ message, text, note })),
      mentions: mentions.filter((mention) => text.includes(`@${mention.label}`)),
      files: attached.map((item) => item.file),
    })
    if (!delivered) return

    for (const item of attached) URL.revokeObjectURL(item.address)

    setBody("")
    setAttached([])
    setMentions([])
    draft.clear()

    onSend()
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
        <IconPlayerStopFilled aria-hidden="true" />
      </Button>
    </Tooltip>
  )

  return (
    <>
      <form
        className="mx-auto w-full max-w-3xl p-4 pt-0"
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
        {dock}

        <div
          className={`flex flex-col gap-2 rounded-xl border bg-surface p-2 outline-ink has-[textarea:focus-visible]:outline-2 ${dock ? "rounded-t-none border-t-0" : ""} ${dragging ? "border-accent border-dashed" : "border-edge"}`}
        >
          {draft.reply && (
            <p className="flex items-center gap-2 rounded-md bg-hover py-0.5 pr-0.5 pl-2 text-muted">
              <IconCornerUpLeft aria-hidden="true" className="size-3.5 shrink-0" />
              <span className="min-w-0 flex-1 truncate">“{draft.reply.body}”</span>
              <Button
                variant="ghost"
                size="icon"
                aria-label="Remove the reply"
                className="size-6"
                onClick={() => draft.setReply(null)}
              >
                <IconX aria-hidden="true" />
              </Button>
            </p>
          )}

          {draft.quotes.length + attached.length > 0 && (
            <ul className="flex flex-wrap gap-2 px-0.5 pt-1">
              {draft.quotes.map((quote) => (
                <Removable key={quote.id} label="Remove the answer" onRemove={() => draft.removeQuote(quote.id)}>
                  <button
                    type="button"
                    onClick={() => draft.open(quote)}
                    className="flex h-14 w-44 cursor-default flex-col justify-center rounded-md border border-line px-2.5 text-left outline-ink hover:bg-hover focus-visible:outline-2"
                  >
                    <span className="truncate">{quote.note || `“${quote.text}”`}</span>
                    {quote.note && <span className="truncate text-muted text-xs">“{quote.text}”</span>}
                  </button>
                </Removable>
              ))}

              {attached.map((item, index) => (
                <Removable key={`${item.file.name}-${index}`} label="Remove the file" onRemove={() => detach(item)}>
                  {item.address ? (
                    <Thumbnail
                      picture={{ name: item.file.name, address: item.address }}
                      onOpen={() => setViewing(pictures.findIndex((picture) => picture.address === item.address))}
                    />
                  ) : (
                    <FileCard name={item.file.name} />
                  )}
                </Removable>
              ))}
            </ul>
          )}

          <MentionInput
            ref={field}
            bare
            autoResize
            rows={1}
            aria-label={placeholder}
            placeholder={placeholder}
            submitShortcut="enter"
            className="px-1.5 pt-1"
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

          {problem && <p className="px-1.5 text-danger">{problem}</p>}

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
                <IconPaperclip aria-hidden="true" />
              </Button>
            </Tooltip>

            {children}

            <div className="ml-auto flex items-center gap-1.5">
              {running && !thread && stopButton}
              {running && thread ? (
                stopButton
              ) : (
                <Button type="submit" variant="primary" size="icon" aria-label="Send">
                  <IconArrowUp aria-hidden="true" />
                </Button>
              )}
            </div>
          </div>
        </div>
      </form>

      <Viewer pictures={pictures} index={viewing} onIndexChange={setViewing} />

      <Popover open={Boolean(draft.target)} onOpenChange={(open) => !open && draft.close()}>
        <PopoverContent
          anchor={draft.target?.range}
          side="top"
          align="start"
          className="flex w-96 max-w-[calc(100vw-2rem)] flex-col gap-1.5"
        >
          {draft.target && (
            <Answer
              key={draft.target.quote?.id}
              target={draft.target}
              onSend={(quote) => deliver({ body: "", quotes: [quote], mentions: [], files: [] })}
              onDone={() => field.current?.focus()}
            />
          )}
        </PopoverContent>
      </Popover>
    </>
  )
}

function Answer({ target, onSend, onDone }: { target: Target; onSend: (quote: Quote) => void; onDone: () => void }) {
  const draft = useDraft()
  const field = useRef<HTMLInputElement>(null)
  const [note, setNote] = useState(target.quote?.note ?? "")
  const text = note.trim()

  useShortcut("mod+c", () => navigator.clipboard.writeText(target.text), {
    layer: field,
    when: () => field.current?.selectionStart === field.current?.selectionEnd,
  })

  function keep() {
    if (target.quote) draft.editQuote(target.quote.id, text)
    else draft.addQuote(target, text)

    done()
  }

  function send() {
    if (!text) return

    onSend({ message: target.message, text: target.text, note: text })
    remove()
  }

  function remove() {
    if (target.quote) draft.removeQuote(target.quote.id)

    done()
  }

  function done() {
    document.getSelection()?.removeAllRanges()
    draft.close()
    onDone()
  }

  function press(event: KeyboardEvent) {
    if (event.key !== "Enter") return

    event.preventDefault()

    if (event.metaKey || event.ctrlKey) send()
    else keep()
  }

  return (
    <>
      {target.quote && (
        <p className="mx-2 mt-1 line-clamp-2 border-edge border-l-2 pl-2 text-muted text-xs">{target.text}</p>
      )}

      <div className="flex items-center gap-1">
        <Input
          ref={field}
          bare
          aria-label="Answer this part"
          placeholder="Answer this part"
          className="px-2"
          value={note}
          onChange={(event) => setNote(event.currentTarget.value)}
          onKeyDown={press}
        />

        {target.quote ? (
          <Tooltip text="Delete">
            <Button variant="ghost" size="icon" aria-label="Delete the answer" onClick={remove}>
              <IconTrash aria-hidden="true" />
            </Button>
          </Tooltip>
        ) : (
          <Tooltip text="Add to message" shortcut="enter">
            <Button variant="ghost" size="sm" onClick={keep}>
              Add
            </Button>
          </Tooltip>
        )}

        <Tooltip text="Send now" shortcut="mod+enter">
          <Button
            variant="primary"
            size="icon"
            aria-label="Send now"
            disabled={!text}
            focusableWhenDisabled
            onClick={send}
          >
            <IconArrowUp aria-hidden="true" />
          </Button>
        </Tooltip>
      </div>
    </>
  )
}

function Removable({ label, onRemove, children }: { label: string; onRemove: () => void; children: ReactNode }) {
  return (
    <li className="group/item relative">
      {children}
      <button
        type="button"
        aria-label={label}
        onClick={onRemove}
        className="absolute -top-1.5 -right-1.5 grid size-5 cursor-default place-items-center rounded-full border border-line bg-surface text-muted opacity-0 outline-ink hover:text-ink focus-visible:opacity-100 focus-visible:outline-2 group-hover/item:opacity-100 pointer-coarse:opacity-100"
      >
        <IconX aria-hidden="true" className="size-3" />
      </button>
    </li>
  )
}
