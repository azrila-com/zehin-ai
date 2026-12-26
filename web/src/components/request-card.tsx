import { IconCheck, IconChevronUp, IconMessageCircle, IconX } from "@tabler/icons-react"
import { Link } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@zehin/ui/collapsible"
import { Kbd, useShortcut } from "@zehin/ui/shortcuts"
import { Textarea } from "@zehin/ui/textarea"
import { Tooltip } from "@zehin/ui/tooltip"
import {
  type ComponentProps,
  type FocusEvent,
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useRef,
  useState,
} from "react"
import { api, messageOf, type Request, type Thread } from "../api"
import { formatAgo } from "../time"

type Decide = (choice: string, more?: { answer?: string; part?: string }) => void

type CardProps = {
  request: Request
  thread?: string
  folded?: boolean
  hint?: boolean
  onPick?: (seq: number | null) => void
}

type BodyProps = {
  request: Request
  details?: boolean
  onDetails?: (open: boolean) => void
  decide?: Decide
}

const chosen: Record<string, string> = {
  once: "Allowed once",
  always: "Always allowed",
  deny: "Denied",
  accept: "Accepted",
  decline: "Declined",
  retry: "Retry",
  stop: "Stopped",
  answer: "Answered",
}

const refused = ["deny", "decline", "stop"]

const drafts = new Map<string, string>()

export function step(by: number, from: Element | null = document.activeElement) {
  const scope = document.querySelector("[data-thread]") ?? document
  const cards = [...scope.querySelectorAll<HTMLElement>('[data-request="open"]')]
  const at = cards.findIndex((card) => card.contains(from))

  cards[at < 0 && by < 0 ? cards.length - 1 : at + by]?.focus()
}

export function useRequestKeys() {
  useShortcut("j", () => step(1), { repeat: true })
  useShortcut("k", () => step(-1), { repeat: true })
  useShortcut("mod+z", () => [...document.querySelectorAll<HTMLElement>("[data-undo]")].at(-1)?.click(), {
    allowInInput: false,
  })
}

export function RequestQueue({ requests, threads = [] }: { requests: Request[]; threads?: Thread[] }) {
  const names = new Map(threads.map((thread) => [thread.id, thread.name]))
  const open = requests.filter((request) => request.state === "open")
  const [picked, setPicked] = useState(() => (open.length === 1 ? open[0].seq : null))
  const shown = picked === null ? undefined : (open.find((request) => request.seq >= picked) ?? open.at(-1))

  return (
    <ul className="@container max-h-[50dvh] divide-y divide-line overflow-auto rounded-t-xl border border-edge border-b-line bg-surface">
      {requests.map((request) => (
        <RequestCard
          key={request.id}
          request={request}
          thread={names.get(request.thread ?? "")}
          folded={request !== shown}
          hint={request === open[0]}
          onPick={setPicked}
        />
      ))}
    </ul>
  )
}

export function RequestCard({ request, thread, folded, hint, onPick }: CardProps) {
  const decide = api.useMutation("post", "/api/requests/{request}/decision")
  const item = useRef<HTMLLIElement>(null)
  const [details, setDetails] = useState(false)
  const { payload } = request
  const who = thread ?? (request.thread ? undefined : "Coordinator")
  const source = [payload.connector, payload.account].filter(Boolean).join(" · ")

  const choose: Decide = (choice, more) =>
    decide.mutate({ params: { path: { request: request.id } }, body: { choice, ...more } })

  function pick(event: FocusEvent<HTMLLIElement>) {
    if (event.target === event.currentTarget || !folded) onPick?.(request.seq)
  }

  function press(event: KeyboardEvent<HTMLLIElement>) {
    if (event.target !== event.currentTarget || event.metaKey || event.ctrlKey || event.altKey) return

    const card = event.currentTarget
    const digit = /^Digit(\d)$/.exec(event.code)?.[1]
    const choice = digit && card.querySelector<HTMLElement>(`[data-choice="${digit}"]`)

    if (event.key === "ArrowDown") step(1)
    else if (event.key === "ArrowUp") step(-1)
    else if (event.repeat) return
    else if (choice) {
      choice.click()
      step(1)
    } else if (event.key === " ") setDetails(!details)
    else if (event.key === "Enter") card.querySelector("textarea")?.focus()
    else return

    event.preventDefault()
  }

  return (
    <li
      ref={item}
      data-request={request.state}
      tabIndex={-1}
      onFocus={pick}
      onKeyDown={press}
      className="group/request -outline-offset-2 outline-ink first:rounded-t-xl pointer-fine:focus:outline-2"
    >
      {request.state === "chosen" ? (
        <Undo request={request} who={who} onUndo={() => item.current?.focus()} />
      ) : folded ? (
        <button
          type="button"
          onClick={() => item.current?.focus()}
          className="flex w-full cursor-default flex-wrap items-center gap-x-2 px-3 py-1.5 text-left outline-ink -outline-offset-2 hover:bg-hover focus-visible:outline-2 pointer-coarse:py-2.5"
        >
          <Mark kind={request.kind} />
          {who && <span className="min-w-0 flex-1 truncate @md:w-40 @md:flex-none">{who}</span>}
          <span
            className={`truncate text-muted ${who ? "order-last w-full pl-3.5 @md:order-none @md:w-auto @md:flex-1 @md:pl-0" : "min-w-0 flex-1"}`}
          >
            {request.title}
          </span>
          <span className="shrink-0 text-muted text-xs">{formatAgo(request.at)}</span>
          {hint && <Kbd keys="j" />}
        </button>
      ) : (
        <div className="flex select-text flex-col gap-2 p-3">
          <header className="flex flex-wrap items-center gap-x-2 text-muted text-xs">
            <Mark kind={request.kind} />

            {who && request.thread && (
              <Link
                to="/projects/$project"
                params={{ project: request.project }}
                search={{ thread: request.thread }}
                className="inline-flex min-w-0 cursor-default items-center gap-1 rounded text-ink outline-ink hover:underline focus-visible:outline-2"
              >
                <IconMessageCircle aria-hidden="true" className="size-3.5 shrink-0" />
                <span className="truncate">{who}</span>
              </Link>
            )}
            {who && !request.thread && <span className="text-ink">{who}</span>}
            {source && <span>{source}</span>}
            {request.unchecked && <span className="text-accent">Not checked</span>}

            <span className="ml-auto flex items-center gap-2">
              {formatAgo(request.at)}
              {hint && <Kbd keys="j" className="pointer-fine:group-focus/request:hidden" />}
              {onPick && (
                <Tooltip text="Hide">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Hide the request"
                    className="size-6"
                    onClick={() => onPick(null)}
                  >
                    <IconChevronUp aria-hidden="true" />
                  </Button>
                </Tooltip>
              )}
            </span>
          </header>

          <h3 className="font-medium">{request.title}</h3>

          <RequestBody request={request} details={details} onDetails={setDetails} decide={choose} />

          {request.kind !== "resource" && <Choices request={request} decide={choose} pending={decide.isPending} />}

          {decide.error && <p className="text-danger">{messageOf(decide.error)}</p>}
        </div>
      )}
    </li>
  )
}

export function RequestBody({ request, details, onDetails, decide }: BodyProps) {
  const { payload } = request
  const question = payload.question?.startsWith(request.title)
    ? payload.question.slice(request.title.length).trim()
    : payload.question

  return (
    <>
      {payload.content && (
        <blockquote className="max-h-60 overflow-auto whitespace-pre-wrap border-edge border-l-2 pl-2.5 [overflow-wrap:anywhere]">
          {payload.content}
        </blockquote>
      )}
      {question && <p className="max-h-60 overflow-auto whitespace-pre-wrap">{question}</p>}
      {payload.error && <p className="whitespace-pre-wrap text-danger">{payload.error}</p>}
      {payload.reason && request.kind !== "resource" && <p className="text-muted">{payload.reason}</p>}

      {payload.inputs !== undefined && (
        <Collapsible open={details} onOpenChange={onDetails}>
          <CollapsibleTrigger className="text-muted text-xs underline underline-offset-2">Details</CollapsibleTrigger>
          <CollapsiblePanel>
            <pre className="mt-1 max-h-60 overflow-auto rounded border border-line p-2 text-xs">
              {JSON.stringify(payload.inputs, null, 2)}
            </pre>
          </CollapsiblePanel>
        </Collapsible>
      )}

      {request.kind === "resource" && <Parts request={request} decide={decide} />}
    </>
  )
}

function Undo({ request, who, onUndo }: { request: Request; who?: string; onUndo: () => void }) {
  const undo = api.useMutation("delete", "/api/requests/{request}/decision")
  const left = useLeft(request.actsAt)
  const [total] = useState(left)
  const Icon = refused.includes(request.decision?.choice ?? "") ? IconX : IconCheck

  function reopen() {
    undo.mutate({ params: { path: { request: request.id } } })
    onUndo()
  }

  return (
    <div className="relative flex flex-wrap items-center gap-x-2 px-3 py-1.5">
      <Icon aria-hidden="true" className="size-3.5 shrink-0" />
      <p className="min-w-0 flex-1 truncate">
        <span className="font-medium">{decisionOf(request)}</span>
        {` · ${[who, request.title].filter(Boolean).join(" · ")}`}
      </p>
      <span className="shrink-0 text-muted tabular-nums">in {Math.ceil(left / 1000)} s</span>
      <Button size="sm" data-undo="" onClick={reopen}>
        Undo
        <Kbd keys="mod+z" />
      </Button>

      {undo.error && <p className="w-full text-danger">{messageOf(undo.error)}</p>}

      <span
        aria-hidden="true"
        className="absolute bottom-0 left-0 h-0.5 bg-edge transition-[width] duration-250 ease-linear"
        style={{ width: `${(left / total) * 100}%` }}
      />
    </div>
  )
}

function Mark({ kind }: { kind: Request["kind"] }) {
  if (kind === "question")
    return (
      <b role="img" aria-label="Question" className="w-1.5 shrink-0 text-center text-accent text-xs">
        ?
      </b>
    )

  if (kind === "failure" || kind === "sign-in")
    return (
      <b role="img" aria-label="Problem" className="w-1.5 shrink-0 text-center text-danger text-xs">
        !
      </b>
    )

  return <span role="img" aria-label="Decision" className="size-1.5 shrink-0 rounded-full bg-accent" />
}

function Choices({ request, decide, pending }: { request: Request; decide: Decide; pending: boolean }) {
  const { payload } = request

  switch (request.kind) {
    case "tool":
    case "environment": {
      const scope =
        request.kind === "tool"
          ? `Always allow saves “${payload.tool}” for ${payload.connector} in this project.`
          : "Always allow lets every thread of this project run code in its own environment."

      return (
        <>
          <Row>
            <Choice digit={1} variant="primary" disabled={pending} onClick={() => decide("once")}>
              Allow once
            </Choice>
            <Tooltip text={scope}>
              <Choice digit={2} disabled={pending} onClick={() => decide("always")}>
                Always allow
              </Choice>
            </Tooltip>
            <Choice digit={3} variant="ghost" className="ml-auto" disabled={pending} onClick={() => decide("deny")}>
              Deny
            </Choice>
          </Row>
          <p className="text-muted text-xs pointer-fine:hidden">{scope}</p>
        </>
      )
    }

    case "account":
      return (
        <Row>
          {payload.accounts?.map((account, index) => (
            <Choice key={account.id} digit={index + 1} disabled={pending} onClick={() => decide(account.id)}>
              {account.label}
            </Choice>
          ))}
        </Row>
      )

    case "interval":
      return (
        <Row>
          <Choice digit={1} variant="primary" disabled={pending} onClick={() => decide("accept")}>
            Check {payload.interval}
          </Choice>
          <Choice digit={2} variant="ghost" className="ml-auto" disabled={pending} onClick={() => decide("decline")}>
            Decline
          </Choice>
        </Row>
      )

    case "failure":
      return (
        <Row>
          <Choice digit={1} variant="primary" disabled={pending} onClick={() => decide("retry")}>
            Retry
          </Choice>
          <Choice digit={2} disabled={pending} onClick={() => decide("stop")}>
            Stop
          </Choice>
        </Row>
      )

    case "sign-in":
      return (
        <Row>
          <Choice digit={1} render={<Link to="/settings/providers" />}>
            Open Providers
          </Choice>
          <Choice digit={2} variant="primary" disabled={pending} onClick={() => decide("retry")}>
            Retry
          </Choice>
        </Row>
      )

    default:
      return <Answer id={request.id} decide={decide} pending={pending} />
  }
}

function Parts({ request, decide }: { request: Request; decide?: Decide }) {
  return (
    <ul className="flex flex-col gap-1.5">
      {request.payload.parts?.map((part) => (
        <li key={part.id} className="flex flex-wrap items-center gap-2 rounded-md border border-line px-2.5 py-1.5">
          <div className="min-w-0 flex-1">
            <p className="truncate font-medium">{part.label}</p>
            <p className="text-muted text-xs">{[part.account, part.reason].filter(Boolean).join(" · ")}</p>
          </div>

          {part.choice && <span className="text-muted">{part.choice === "connect" ? "Connected" : "Declined"}</span>}

          {!part.choice && decide && (
            <>
              <Button size="sm" variant="primary" onClick={() => decide("connect", { part: part.id })}>
                Connect
              </Button>
              <Button size="sm" onClick={() => decide("decline", { part: part.id })}>
                Decline
              </Button>
            </>
          )}
        </li>
      ))}

      {request.state === "open" && (
        <li>
          <Link
            to="/projects/$project/settings/connectors"
            params={{ project: request.project }}
            className="text-muted text-xs underline underline-offset-2 hover:text-ink"
          >
            Open project Settings
          </Link>
        </li>
      )}
    </ul>
  )
}

type ChoiceProps = Omit<ComponentProps<typeof Button>, "children"> & { digit: number; children: ReactNode }

function Choice({ digit, children, ...props }: ChoiceProps) {
  return (
    <Button data-choice={digit} {...props}>
      {children}
      <Kbd keys={String(digit)} className="hidden pointer-fine:group-focus/request:inline" />
    </Button>
  )
}

function Answer({ id, decide, pending }: { id: string; decide: Decide; pending: boolean }) {
  const [answer, setAnswer] = useState(drafts.get(id) ?? "")
  const text = answer.trim()

  function write(value: string) {
    setAnswer(value)
    drafts.set(id, value)
  }

  function send() {
    if (text) decide("answer", { answer: text })

    return Boolean(text)
  }

  return (
    <div className="flex items-end gap-2">
      <Textarea
        autoResize
        rows={1}
        aria-label="Your answer"
        placeholder="Write your answer"
        value={answer}
        onValueChange={(value) => write(value)}
        submitShortcut="enter"
        onSubmit={() => send() && step(1)}
      />
      <Button variant="primary" disabled={pending} onClick={send}>
        Answer
      </Button>
    </div>
  )
}

function Row({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-center gap-2">{children}</div>
}

function useLeft(until: string | null) {
  const [now, setNow] = useState(Date.now)

  useEffect(() => {
    const ticking = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(ticking)
  }, [])

  return Math.max(0, Date.parse(until ?? "") - now)
}

export function decisionOf(request: Request) {
  const choice = request.decision?.choice ?? ""
  const account = request.payload.accounts?.find((option) => option.id === choice)

  if (account) return `Account: ${account.label}`

  return chosen[choice] ?? choice
}
