import { Link } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@zehin/ui/collapsible"
import { Kbd, useShortcut } from "@zehin/ui/shortcuts"
import { Textarea } from "@zehin/ui/textarea"
import { type ComponentProps, type KeyboardEvent, type ReactNode, useEffect, useState } from "react"
import { api, messageOf, type Request } from "../api"

type Decide = (choice: string, more?: { answer?: string; part?: string }) => void

const chosen: Record<string, string> = {
  once: "Allowed once",
  always: "Added to the allowlist",
  deny: "Denied",
  accept: "Accepted",
  decline: "Declined",
  retry: "Retry",
  stop: "Stopped",
  answer: "Answered",
}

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

export function RequestCard({ request, thread }: { request: Request; thread?: string }) {
  const decide = api.useMutation("post", "/api/requests/{request}/decision")
  const undo = api.useMutation("delete", "/api/requests/{request}/decision")
  const [details, setDetails] = useState(false)
  const path = { path: { request: request.id } }
  const { payload } = request
  const open = request.state === "open"

  const choose: Decide = (choice, more) => decide.mutate({ params: path, body: { choice, ...more } })
  const context = [payload.connector, payload.account, thread].filter(Boolean).join(" · ")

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
      id={`request-${request.id}`}
      data-request={request.state}
      tabIndex={open ? -1 : undefined}
      onKeyDown={press}
      className={`group/request flex scroll-mt-4 select-text flex-col gap-2 rounded-lg border bg-surface p-3 outline-ink outline-offset-2 pointer-fine:focus:outline-2 ${open ? "border-accent" : "border-line"}`}
    >
      <h3 className="font-medium">{request.title}</h3>

      {payload.content && (
        <p className="max-h-60 overflow-auto whitespace-pre-wrap [overflow-wrap:anywhere]">{payload.content}</p>
      )}
      {payload.question && payload.question !== request.title && (
        <p className="whitespace-pre-wrap">{payload.question}</p>
      )}
      {payload.error && <p className="whitespace-pre-wrap text-danger">{payload.error}</p>}
      {payload.reason && request.kind !== "resource" && <p className="text-muted">{payload.reason}</p>}
      {context && <p className="text-muted text-xs">{context}</p>}
      {request.unchecked && <p className="text-accent text-xs">Not checked</p>}

      {payload.inputs !== undefined && (
        <Collapsible open={details} onOpenChange={setDetails}>
          <CollapsibleTrigger className="text-muted text-xs underline underline-offset-2">Details</CollapsibleTrigger>
          <CollapsiblePanel>
            <pre className="mt-1 max-h-60 overflow-auto rounded border border-line p-2 text-xs">
              {JSON.stringify(payload.inputs, null, 2)}
            </pre>
          </CollapsiblePanel>
        </Collapsible>
      )}

      {request.kind === "resource" && <Parts request={request} decide={choose} />}
      {open && request.kind !== "resource" && <Choices request={request} decide={choose} pending={decide.isPending} />}

      {request.state === "chosen" && (
        <p className="flex items-center gap-2">
          {decisionOf(request)}
          <Button size="sm" data-undo="" onClick={() => undo.mutate({ params: path })}>
            Undo <Countdown until={request.actsAt} />
            <Kbd keys="mod+z" />
          </Button>
        </p>
      )}

      {request.state === "settled" && request.kind !== "resource" && (
        <p className="text-muted">
          {decisionOf(request)}
          {request.outcome && ` · ${request.outcome}`}
        </p>
      )}

      {request.state === "closed" && <p className="text-muted">Closed. {request.outcome}</p>}
      {request.state === "held" && <p className="text-muted">Waits for the check after Restore.</p>}

      {(decide.error || undo.error) && <p className="text-danger">{messageOf(decide.error ?? undo.error)}</p>}
    </li>
  )
}

function Choices({ request, decide, pending }: { request: Request; decide: Decide; pending: boolean }) {
  const { payload } = request

  switch (request.kind) {
    case "tool":
    case "environment":
      return (
        <>
          <Row>
            <Choice digit={1} variant="primary" disabled={pending} onClick={() => decide("once")}>
              Allow once
            </Choice>
            <Choice digit={2} disabled={pending} onClick={() => decide("always")}>
              Add this to allowlist
            </Choice>
            <Choice digit={3} variant="danger" className="ml-auto" disabled={pending} onClick={() => decide("deny")}>
              Deny
            </Choice>
          </Row>
          <p className="text-muted text-xs">
            {request.kind === "tool"
              ? `Add this to allowlist saves “${payload.tool}” for ${payload.connector} in this project. It covers all accounts of ${payload.connector} in this project.`
              : "Add this to allowlist lets every thread of this project run code in its own environment."}
          </p>
        </>
      )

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
          <Choice digit={2} className="ml-auto" disabled={pending} onClick={() => decide("decline")}>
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
      return <Answer decide={decide} pending={pending} />
  }
}

function Parts({ request, decide }: { request: Request; decide: Decide }) {
  return (
    <ul className="flex flex-col gap-1.5">
      {request.payload.parts?.map((part) => (
        <li key={part.id} className="flex flex-wrap items-center gap-2 rounded-md border border-line px-2.5 py-1.5">
          <div className="min-w-0 flex-1">
            <p className="truncate font-medium">{part.label}</p>
            <p className="text-muted text-xs">{[part.account, part.reason].filter(Boolean).join(" · ")}</p>
          </div>

          {part.choice ? (
            <span className="text-muted">{part.choice === "connect" ? "Connected" : "Declined"}</span>
          ) : (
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

function Answer({ decide, pending }: { decide: Decide; pending: boolean }) {
  const [answer, setAnswer] = useState("")
  const text = answer.trim()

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
        onValueChange={(value) => setAnswer(value)}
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

function Countdown({ until }: { until: string | null }) {
  const [now, setNow] = useState(Date.now)

  useEffect(() => {
    const ticking = setInterval(() => setNow(Date.now()), 250)
    return () => clearInterval(ticking)
  }, [])

  return <span className="tabular-nums">{Math.max(0, Math.ceil((Date.parse(until ?? "") - now) / 1000))}</span>
}

function decisionOf(request: Request) {
  const choice = request.decision?.choice ?? ""
  const account = request.payload.accounts?.find((option) => option.id === choice)

  if (account) return `Account: ${account.label}`
  if (choice === "answer") return `Answered: ${request.decision?.answer}`

  return chosen[choice] ?? choice
}
