import type { Message, Note, Request, Step, Thread } from "../api"
import { NoteLine, StepLine, ThreadLine } from "./lines"
import { MessageItem } from "./message"
import { RequestCard } from "./request-card"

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

  const items: Item[] = [
    ...messages.map((message) => ({ seq: message.seq, message })),
    ...steps.map((step) => ({ seq: step.seq, step })),
    ...requests.map((request) => ({ seq: request.seq, request })),
    ...threads.map((thread) => ({ seq: thread.seq, thread })),
    ...notes.map((note) => ({ seq: note.seq, note })),
  ].sort((a, b) => a.seq - b.seq)

  return (
    <ol className="mx-auto flex max-w-3xl select-text flex-col gap-2.5 p-4">
      {items.map((item) => {
        if ("message" in item)
          return <MessageItem key={item.message.id} project={project} message={item.message} earlier={messages} />
        if ("step" in item) return <StepLine key={item.step.id} project={project} step={item.step} always={everyStep} />
        if ("request" in item)
          return (
            <RequestCard key={item.request.id} request={item.request} thread={names.get(item.request.thread ?? "")} />
          )
        if ("thread" in item) return <ThreadLine key={item.thread.id} project={project} thread={item.thread} />

        return <NoteLine key={item.note.id} project={project} note={item.note} />
      })}
    </ol>
  )
}
