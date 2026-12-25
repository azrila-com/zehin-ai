import { Button } from "@zehin/ui/button"
import { Textarea } from "@zehin/ui/textarea"
import { Tooltip } from "@zehin/ui/tooltip"
import { CornerUpLeft, Pencil, Trash2 } from "lucide-react"
import { useState } from "react"
import { api, type Message, messageOf } from "../api"
import { useDraft } from "./draft"
import { Files } from "./files"
import { CopyButton, Markdown } from "./markdown"

type Props = { project: string; message: Message; earlier: Message[] }

const quoted = "line-clamp-2 border-edge border-l-2 pl-2 text-muted text-xs"

export function MessageItem({ project, message, earlier }: Props) {
  const draft = useDraft()
  const [editing, setEditing] = useState(false)
  const mine = message.author === "owner"
  const replied = earlier.find((other) => other.id === message.replyTo)

  return (
    <li
      data-message={message.id}
      className={`group/message flex min-w-0 flex-col gap-1 ${mine ? "max-w-[85%] items-end self-end" : ""}`}
    >
      {replied && (
        <p className={`${quoted} max-w-full`}>
          <span className="font-medium">Reply to: </span>
          {replied.body}
        </p>
      )}

      {message.quotes.map((quote) => (
        <div key={quote.text + quote.note} className="flex max-w-full flex-col gap-0.5">
          <p className={quoted}>{quote.text}</p>
          {quote.note && <p className="whitespace-pre-wrap [overflow-wrap:anywhere]">{quote.note}</p>}
        </div>
      ))}

      {editing && <EditBox project={project} message={message} onClose={() => setEditing(false)} />}
      {!editing && mine && message.body && (
        <p className="whitespace-pre-wrap rounded-lg bg-hover px-3 py-1.5 [overflow-wrap:anywhere]">{message.body}</p>
      )}
      {!editing && !mine && <Markdown text={message.body} />}

      {message.files.length > 0 && <Files project={project} files={message.files} />}

      <footer className="-my-1 flex h-7 items-center gap-0.5 text-muted">
        {message.queued && <span className="pr-1 text-xs">Queued</span>}
        {message.queued && !editing && (
          <QueuedActions project={project} message={message} onEdit={() => setEditing(true)} />
        )}

        <div className="flex opacity-0 transition-opacity focus-within:opacity-100 group-hover/message:opacity-100 pointer-coarse:opacity-100">
          <CopyButton label="Copy the message" read={() => message.body} />
          <Tooltip text="Reply">
            <Button variant="ghost" size="icon" aria-label="Reply" onClick={() => draft.setReply(message)}>
              <CornerUpLeft aria-hidden="true" />
            </Button>
          </Tooltip>
        </div>
      </footer>
    </li>
  )
}

function QueuedActions({ project, message, onEdit }: { project: string; message: Message; onEdit: () => void }) {
  const remove = api.useMutation("delete", "/api/projects/{project}/messages/{message}")

  return (
    <>
      <Tooltip text="Edit">
        <Button variant="ghost" size="icon" aria-label="Edit the queued message" onClick={onEdit}>
          <Pencil aria-hidden="true" />
        </Button>
      </Tooltip>
      <Tooltip text="Delete">
        <Button
          variant="ghost"
          size="icon"
          aria-label="Delete the queued message"
          onClick={() => remove.mutate({ params: { path: { project, message: message.id } } })}
        >
          <Trash2 aria-hidden="true" />
        </Button>
      </Tooltip>
    </>
  )
}

function EditBox({ project, message, onClose }: { project: string; message: Message; onClose: () => void }) {
  const [body, setBody] = useState(message.body)
  const edit = api.useMutation("patch", "/api/projects/{project}/messages/{message}", { onSuccess: onClose })

  function save() {
    if (body.trim()) edit.mutate({ params: { path: { project, message: message.id } }, body: { body: body.trim() } })
  }

  return (
    <div className="flex w-full min-w-64 flex-col gap-1.5">
      <Textarea
        autoFocus
        autoResize
        aria-label="Queued message"
        value={body}
        onValueChange={(value) => setBody(value)}
        submitShortcut="enter"
        onSubmit={save}
        onKeyDown={(event) => {
          if (event.key !== "Escape") return

          event.preventDefault()
          onClose()
        }}
      />
      {edit.error && <p className="text-danger">{messageOf(edit.error)}</p>}
      <div className="flex justify-end gap-1.5">
        <Button size="sm" variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button size="sm" variant="primary" onClick={save}>
          Save
        </Button>
      </div>
    </div>
  )
}
