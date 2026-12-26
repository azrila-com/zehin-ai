import type { Message, Note, Request, Step, Thread } from "../api"
import { NoteLine, RequestLine, StepLine, ThreadLine } from "./lines"
import { MessageItem } from "./message"

type Props = {
  project: string
  messages: Message[]
  steps: Step[]
  requests: Request[]
  threads?: Thread[]
  notes?: Note[]
  everyStep?: boolean
}

type Item =
  | { seq: number; message: Message }
  | { seq: number; step: Step }
  | { seq: number; request: Request }
  | { seq: number; thread: Thread }
  | { seq: number; note: Note }

export function Timeline({ project, messages, steps, requests, threads = [], notes = [], everyStep }: Props) {
  const names = new Map(threads.map((thread) => [thread.id, thread.name]))
  const latest = messages.at(-1)
  const concerned = new Map(steps.map((step) => [step.id, step.threads]))
  const answered = requests.filter((request) => request.state !== "open" && request.state !== "chosen")

  const items: Item[] = [
    ...messages.map((message) => ({ seq: message.seq, message })),
    ...steps.map((step) => ({ seq: step.seq, step })),
    ...answered.map((request) => ({ seq: request.seq, request })),
    ...threads.map((thread) => ({ seq: thread.seq, thread })),
    ...notes.map((note) => ({ seq: note.seq, note })),
  ].sort((a, b) => a.seq - b.seq)

  const started = startedBy(items)
  const listed = new Set([...started.values()].flat())

  const about = (message: Message) =>
    message.author === "coordinator"
      ? threads.filter((thread) => concerned.get(message.step ?? "")?.includes(thread.id))
      : []

  return (
    <ol className="mx-auto flex max-w-3xl flex-col gap-2.5 p-4 [&>[data-thread-line]+[data-thread-line]]:-mt-2.5">
      {items.map((item) => {
        if ("message" in item)
          return (
            <MessageItem
              key={item.message.id}
              project={project}
              message={item.message}
              earlier={messages}
              latest={item.message === latest}
              about={about(item.message)}
              started={started.get(item.message.id)}
            />
          )
        if ("step" in item) return <StepLine key={item.step.id} project={project} step={item.step} always={everyStep} />
        if ("request" in item)
          return (
            <RequestLine key={item.request.id} request={item.request} thread={names.get(item.request.thread ?? "")} />
          )
        if ("thread" in item)
          return listed.has(item.thread) ? null : (
            <ThreadLine key={item.thread.id} project={project} thread={item.thread} />
          )

        return <NoteLine key={item.note.id} project={project} note={item.note} />
      })}
    </ol>
  )
}

function startedBy(items: Item[]) {
  const started = new Map<string, Thread[]>()
  let fresh: Thread[] = []

  for (const item of items) {
    if ("step" in item) fresh = []
    if ("thread" in item) fresh.push(item.thread)

    if ("message" in item && item.message.author === "coordinator") {
      started.set(item.message.id, fresh)
      fresh = []
    }
  }

  return started
}
