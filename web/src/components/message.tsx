import { IconCornerUpLeft, IconPencil, IconTrash } from "@tabler/icons-react"
import { Button } from "@zehin/ui/button"
import { useShortcut } from "@zehin/ui/shortcuts"
import { Textarea } from "@zehin/ui/textarea"
import { Tooltip } from "@zehin/ui/tooltip"
import { useState } from "react"
import { api, type Message, messageOf, type Thread } from "../api"
import { inDesktopApp } from "../events"
import { useDraft } from "./draft"
import { Files } from "./files"
import { About, ThreadLine } from "./lines"
import { CopyButton, Markdown } from "./markdown"
import { selecting } from "./shortcuts"

type Props = {
  project: string
  message: Message
  earlier: Message[]
  latest: boolean
  about?: Thread[]
  started?: Thread[]
}

const quoted = "line-clamp-2 border-edge border-l-2 pl-2 text-muted text-xs"
const hidden = "opacity-0 focus-within:opacity-100 group-hover/message:opacity-100 pointer-coarse:opacity-100"
const replyKeys = inDesktopApp ? "mod+r" : undefined

export function useMessageKeys() {
  usePointerKeys("mod+c", "copy", () => !selecting())
  usePointerKeys(replyKeys, "reply")
  usePointerKeys("mod+e", "edit")
}

function usePointerKeys(keys: string | undefined, action: string, allowed = () => true) {
  const button = () => {
    const scope = document.querySelector("[data-thread]") ?? document
    const message = document.querySelector("[data-message]:hover") ?? scope.querySelector("[data-latest]")

    return (
      document.querySelector<HTMLElement>(`[data-code]:hover [data-action="${action}"]`) ??
      message?.querySelector<HTMLElement>(`:scope > footer [data-action="${action}"]`)
    )
  }

  useShortcut(keys, () => button()?.click(), { when: () => allowed() && Boolean(button()) })
}

export function MessageItem({ project, message, earlier, latest, about = [], started = [] }: Props) {
  const draft = useDraft()
  const [editing, setEditing] = useState(false)
  const relayed = message.author === "coordinator" && message.thread !== null
  const mine = message.author === "owner" || relayed
  const replied = earlier.find((other) => other.id === message.replyTo)
  const shown = latest && (!mine || message.queued)

  return (
    <li
      data-message={message.id}
      data-latest={shown ? "" : undefined}
      className={`group/message flex min-w-0 flex-col gap-1 ${mine ? "max-w-[85%] items-end self-end" : ""}`}
    >
      {about.length > 0 && <About project={project} threads={about} />}
      {relayed && <p className="text-muted text-xs">Coordinator</p>}

      {replied && (
        <p className={`${quoted} max-w-full`}>
          <span className="font-medium">Reply to: </span>
          {replied.body}
        </p>
      )}

      {message.quotes.map((quote) => (
        <div key={quote.text + quote.note} className="flex max-w-full flex-col gap-0.5">
          <p className={quoted}>{quote.text}</p>
          {quote.note && <p className="select-text whitespace-pre-wrap [overflow-wrap:anywhere]">{quote.note}</p>}
        </div>
      ))}

      {editing && <EditBox project={project} message={message} onClose={() => setEditing(false)} />}
      {!editing && mine && message.body && (
        <p className="select-text whitespace-pre-wrap rounded-lg bg-hover px-3 py-1.5 [overflow-wrap:anywhere]">
          {message.body}
        </p>
      )}
      {!editing && !mine && <Markdown text={message.body} />}

      {message.files.length > 0 && <Files project={project} files={message.files} />}

      {started.length > 0 && (
        <ul className="flex min-w-0 flex-col items-start">
          {started.map((thread) => (
            <ThreadLine key={thread.id} project={project} thread={thread} />
          ))}
        </ul>
      )}

      <footer className="pointer-events-none -my-1 flex h-7 items-center gap-0.5 text-muted *:pointer-events-auto group-hover/message:sticky group-hover/message:bottom-1">
        {message.queued && !editing && (
          <QueuedActions project={project} message={message} onEdit={() => setEditing(true)} />
        )}

        {!message.queued && (
          <div className={`flex rounded-md bg-canvas transition-opacity ${latest && !mine ? "" : hidden}`}>
            <CopyButton label="Copy the message" read={() => message.body} />
            <Tooltip text="Reply" shortcut={replyKeys}>
              <Button
                variant="ghost"
                size="icon"
                data-action="reply"
                aria-label="Reply"
                onClick={() => draft.setReply(message)}
              >
                <IconCornerUpLeft aria-hidden="true" />
              </Button>
            </Tooltip>
          </div>
        )}
      </footer>
    </li>
  )
}

function QueuedActions({ project, message, onEdit }: { project: string; message: Message; onEdit: () => void }) {
  const remove = api.useMutation("delete", "/api/projects/{project}/messages/{message}")

  return (
    <>
      <Tooltip text="Edit" shortcut="mod+e">
        <Button variant="ghost" size="icon" data-action="edit" aria-label="Edit the queued message" onClick={onEdit}>
          <IconPencil aria-hidden="true" />
        </Button>
      </Tooltip>
      <Tooltip text="Delete">
        <Button
          variant="ghost"
          size="icon"
          aria-label="Delete the queued message"
          onClick={() => remove.mutate({ params: { path: { project, message: message.id } } })}
        >
          <IconTrash aria-hidden="true" />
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
