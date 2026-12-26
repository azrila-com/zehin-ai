import { IconChevronRight, IconMessageCircle } from "@tabler/icons-react"
import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@zehin/ui/collapsible"
import { Popover, PopoverContent, PopoverTrigger } from "@zehin/ui/popover"
import { Tooltip } from "@zehin/ui/tooltip"
import { useState } from "react"
import { type Note, providers, type Request, type Step, stepOf, type Thread } from "../api"
import { useWritten } from "../events"
import { StatusMark, statusLabel } from "../status"
import { formatTime } from "../time"
import { Markdown } from "./markdown"
import { decisionOf, RequestBody } from "./request-card"

const line = "flex min-w-0 items-center gap-1.5 text-muted text-xs"

const pill =
  "min-w-0 cursor-default items-center gap-1.5 rounded-md px-1.5 outline-ink hover:bg-hover hover:text-ink focus-visible:outline-2"

const chip = "inline-flex max-w-full py-0.5 pointer-coarse:py-1.5"

const curve =
  "relative flex min-w-0 pl-3 text-xs before:absolute before:left-px before:w-2.5 before:border-edge before:border-l"

const saved: Record<Note["kind"], string> = {
  goal: "Saved the project goal",
  instruction: "Saved a project instruction",
  memory: "Saved to project memory",
  status: "",
}

export function StepLine({ project, step, always }: { project: string; step: Step; always?: boolean }) {
  const [open, setOpen] = useState(false)

  if (step.state === "running") return <Running step={step} />
  if (step.state === "limited") return <Limited step={step} />
  if (step.state === "done" && !step.summary && !always) return null

  return (
    <li>
      <Collapsible open={open} onOpenChange={setOpen}>
        <CollapsibleTrigger className={`${line} group/step max-w-full`}>
          <IconChevronRight
            aria-hidden="true"
            className="size-3.5 shrink-0 transition-transform group-data-open/step:rotate-90"
          />
          <span className={`truncate ${step.state === "failed" ? "text-danger" : ""}`}>{describe(step)}</span>
        </CollapsibleTrigger>
        <CollapsiblePanel className="pt-2 pl-5">
          {open && <Details project={project} step={step.id} />}
        </CollapsiblePanel>
      </Collapsible>
    </li>
  )
}

function describe(step: Step) {
  const done = step.summary || "Answered"

  if (step.state === "stopped") return `Stopped. ${step.summary}`
  if (step.state === "failed") return `Failed. ${step.error ?? ""}`

  return done
}

function Running({ step }: { step: Step }) {
  const text = useWritten(step.id, step.output)

  return (
    <li className="flex min-w-0 flex-col gap-2">
      {text && <Markdown text={text} />}
      <p className={line} aria-live="polite">
        <span aria-hidden="true" className="size-1.5 shrink-0 animate-pulse rounded-full bg-ink" />
        Working with {step.model}
      </p>
    </li>
  )
}

function Limited({ step }: { step: Step }) {
  const { data } = useSuspenseQuery(providers)
  const provider = data.find((candidate) => candidate.name === step.provider)

  return (
    <li className={`${line} text-accent`}>
      {provider?.label} reached its usage limit.
      {provider?.limitedUntil && ` Work continues at ${formatTime(provider.limitedUntil)}.`}
    </li>
  )
}

function Details({ project, step }: { project: string; step: string }) {
  const { data } = useQuery(stepOf(project, step))

  if (!data) return <p className="text-muted text-xs">Loading…</p>

  return (
    <div className="flex flex-col gap-3 border-line border-l pl-3 text-xs">
      <p className="text-muted">
        {data.model} · {formatTime(data.startedAt)}
      </p>

      {data.calls.map((call) => (
        <section key={call.id} className="flex flex-col gap-1">
          <h4 className="font-medium">{call.name.replaceAll("_", " ")}</h4>
          <pre className="max-h-40 overflow-auto rounded border border-line bg-surface p-2">
            {JSON.stringify(call.input, null, 2)}
          </pre>
          {call.output && (
            <pre className="max-h-60 overflow-auto whitespace-pre-wrap rounded border border-line bg-surface p-2">
              {call.output}
            </pre>
          )}
        </section>
      ))}

      {data.error && <p className="select-text text-danger">{data.error}</p>}
      {data.output && data.calls.length === 0 && <p className="text-muted">The step used no tool.</p>}
    </div>
  )
}

export function RequestLine({ request, thread }: { request: Request; thread?: string }) {
  const { payload } = request
  const context = [payload.connector, payload.account, thread].filter(Boolean).join(" · ")

  return (
    <li>
      <Collapsible>
        <CollapsibleTrigger className={`${line} group/step max-w-full`}>
          <IconChevronRight
            aria-hidden="true"
            className="size-3.5 shrink-0 transition-transform group-data-open/step:rotate-90"
          />
          <span className="truncate">{told(request)}</span>
        </CollapsibleTrigger>
        <CollapsiblePanel className="pt-2 pl-5">
          <div className="flex select-text flex-col gap-2 border-line border-l pl-3 text-xs">
            {context && <p className="text-muted">{context}</p>}

            <RequestBody request={request} />

            {request.decision?.answer && <p className="whitespace-pre-wrap">{request.decision.answer}</p>}

            {request.decision?.choice === "always" && (
              <Link
                to="/projects/$project/settings/access"
                params={{ project: request.project }}
                className="self-start text-muted underline underline-offset-2 hover:text-ink"
              >
                Open Access
              </Link>
            )}
          </div>
        </CollapsiblePanel>
      </Collapsible>
    </li>
  )
}

function told(request: Request) {
  const parts = request.payload.parts?.map(
    (part) => `${part.label}: ${part.choice === "connect" ? "Connected" : "Declined"}`,
  )

  if (request.state === "held") return `${request.title} · Waits for the check after Restore.`
  if (request.state === "closed") return `Closed · ${request.title} · ${request.outcome}`

  return [decisionOf(request), request.title, ...(parts ?? []), request.outcome].filter(Boolean).join(" · ")
}

type RefProps = { project: string; thread: Thread; row?: boolean; className?: string }

export function ThreadRef({ project, thread, row, className = "" }: RefProps) {
  const shape = row ? "flex w-full py-1 pointer-coarse:py-2.5" : chip
  const tone = thread.status === "resolved" ? "text-muted" : "text-ink"

  return (
    <Tooltip text={statusLabel[thread.status]}>
      <Link
        to="/projects/$project"
        params={{ project }}
        search={{ thread: thread.id }}
        className={`${pill} ${shape} ${tone} ${className}`}
      >
        <IconMessageCircle aria-hidden="true" className="size-3.5 shrink-0" />
        <span className="truncate">{thread.name}</span>
        <StatusMark status={thread.status} />
      </Link>
    </Tooltip>
  )
}

export function ThreadLine({ project, thread }: { project: string; thread: Thread }) {
  return (
    <li
      data-thread-line=""
      className={`${curve} max-w-full before:-top-0.5 before:bottom-1/2 before:rounded-bl-lg before:border-b`}
    >
      <ThreadRef project={project} thread={thread} />
    </li>
  )
}

export function About({ project, threads }: { project: string; threads: Thread[] }) {
  return (
    <div className={`${curve} before:top-1/2 before:-bottom-0.5 before:rounded-tl-lg before:border-t`}>
      {threads.length === 1 ? (
        <ThreadRef project={project} thread={threads[0]} />
      ) : (
        <Popover openOnHover delay={150} closeDelay={150}>
          <PopoverTrigger className={`${pill} ${chip} text-ink data-open:bg-hover`}>
            <IconMessageCircle aria-hidden="true" className="size-3.5 shrink-0" />
            {threads.length} threads
          </PopoverTrigger>
          <PopoverContent side="top" align="start" aria-label={`${threads.length} threads`} className="w-64 text-ui">
            <ul>
              {threads.map((thread) => (
                <li key={thread.id}>
                  <ThreadRef row project={project} thread={thread} />
                </li>
              ))}
            </ul>
          </PopoverContent>
        </Popover>
      )}
    </div>
  )
}

export function NoteLine({ project, note }: { project: string; note: Note }) {
  if (note.kind === "status") return <li className={line}>{note.body}</li>

  return (
    <li className={line}>
      <span className="truncate">
        {saved[note.kind]}: {note.body}
      </span>
      <Link
        to="/projects/$project"
        params={{ project }}
        search={{ tab: "context" }}
        className="shrink-0 underline underline-offset-2 hover:text-ink"
      >
        Edit
      </Link>
    </li>
  )
}
