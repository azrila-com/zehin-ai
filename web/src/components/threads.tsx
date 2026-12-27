import { IconArrowLeft, IconArrowsDiagonal, IconArrowsDiagonalMinimize2, IconDots } from "@tabler/icons-react"
import { useSuspenseQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@zehin/ui/menu"
import { createScrollAreaController, ScrollArea } from "@zehin/ui/scroll-area"
import { Tooltip } from "@zehin/ui/tooltip"
import { useState } from "react"
import { api, knowledge, type Thread, type ThreadView, threadOf, threads } from "../api"
import { useCommand } from "../commands"
import { StatusMark, statuses, statusLabel } from "../status"
import { formatTime } from "../time"
import { Composer } from "./composer"
import { DraftProvider } from "./draft"
import { Files } from "./files"
import { ThreadRef } from "./lines"
import { RequestQueue } from "./request-card"
import { Timeline } from "./timeline"

const open = "data-[status=active]:bg-hover data-[status=active]:text-ink"

export function ThreadList({ project }: { project: string }) {
  const { data } = useSuspenseQuery(threads(project))

  if (data.length === 0) {
    return <p className="p-4 text-muted">No threads yet. The coordinator starts a thread when work needs one.</p>
  }

  return (
    <div className="flex flex-col gap-4 p-3">
      {statuses.map((status) => {
        const group = data.filter((thread) => thread.status === status)

        return (
          group.length > 0 && (
            <section key={status} className="flex flex-col gap-1.5">
              <h3 className="px-1 text-muted text-xs">
                {statusLabel[status]} · {group.length}
              </h3>
              <ul>
                {group.map((thread) => (
                  <li key={thread.id}>
                    <ThreadRef row project={project} thread={thread} className={open} />
                  </li>
                ))}
              </ul>
            </section>
          )
        )
      })}
    </div>
  )
}

export function ThreadPanel({ project, thread, wide }: { project: string; thread: string; wide: boolean }) {
  const { data } = useSuspenseQuery(threadOf(project, thread))
  const { data: saved } = useSuspenseQuery(knowledge(project))
  const [scroll] = useState(createScrollAreaController)
  const delivered = saved.files.filter((file) => file.thread === thread && !file.message)
  const waiting = data.requests.filter((request) => request.state === "open" || request.state === "chosen")
  const running = data.steps.some((step) => step.state === "running")

  return (
    <DraftProvider>
      <div data-thread="" className="flex h-full min-h-0 flex-col">
        <Header project={project} thread={data.thread} wide={wide} />
        {data.thread.environment && <CodeState view={data} />}

        <ScrollArea stickToEnd busy={running} controller={scroll} className="flex-1">
          <section className="mx-auto flex max-w-3xl flex-col gap-1 px-4 pt-4">
            <h3 className="text-muted text-xs">Assignment</h3>
            <p className="select-text whitespace-pre-wrap">{data.thread.assignment}</p>
          </section>

          <Timeline project={project} messages={data.messages} steps={data.steps} requests={data.requests} everyStep />

          {delivered.length > 0 && (
            <section className="mx-auto flex max-w-3xl flex-col gap-1.5 px-4 pb-4">
              <h3 className="text-muted text-xs">Files</h3>
              <Files project={project} files={delivered} />
            </section>
          )}
        </ScrollArea>

        <Composer
          project={project}
          thread={thread}
          saved={data.draft}
          running={running}
          placeholder={`Write to ${data.thread.name}`}
          onSend={() => scroll.scrollToEnd()}
          dock={waiting.length > 0 && <RequestQueue requests={waiting} />}
        />
      </div>
    </DraftProvider>
  )
}

function CodeState({ view }: { view: ThreadView }) {
  return (
    <p className="flex shrink-0 select-text flex-wrap gap-x-3 border-line border-b px-3.5 py-1 text-muted text-xs">
      <span>{view.running ? "The environment runs" : "The environment is stopped"}</span>
      {view.thread.branch && <span>Branch {view.thread.branch}</span>}
      {view.code.map((state) => (
        <span key={state.repository}>
          {state.repository}: {state.published ? "published" : "not published"}
        </span>
      ))}
    </p>
  )
}

function Header({ project, thread, wide }: { project: string; thread: Thread; wide: boolean }) {
  const resolve = api.useMutation("post", "/api/projects/{project}/threads/{thread}/resolve")
  const reopen = api.useMutation("post", "/api/projects/{project}/threads/{thread}/reopen")
  const path = { params: { path: { project, thread: thread.id } } }
  const resolved = thread.status === "resolved"
  const toggle = () => (resolved ? reopen.mutate(path) : resolve.mutate(path))

  useCommand(resolved ? "Reopen the thread" : "Resolve the thread", toggle)

  return (
    <header className="flex shrink-0 flex-col gap-0.5 border-line border-b px-2 py-1.5">
      <div className="flex items-center gap-1">
        <Tooltip text="Back to the project" shortcut="escape">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Back to the project"
            render={<Link to="/projects/$project" params={{ project }} search={{ tab: "threads" }} />}
          >
            <IconArrowLeft aria-hidden="true" />
          </Button>
        </Tooltip>

        <h2 className="min-w-0 flex-1 truncate font-semibold">{thread.name}</h2>

        <span className="flex shrink-0 items-center gap-1.5 text-muted text-xs">
          <StatusMark status={thread.status} />
          {statusLabel[thread.status]}
        </span>

        <Tooltip text={wide ? "Show beside Chat" : "Use the full width"}>
          <Button
            variant="ghost"
            size="icon"
            aria-label={wide ? "Show beside Chat" : "Use the full width"}
            className="max-md:hidden"
            render={
              <Link
                to="/projects/$project"
                params={{ project }}
                search={{ thread: thread.id, wide: !wide || undefined }}
              />
            }
          >
            {wide ? <IconArrowsDiagonalMinimize2 aria-hidden="true" /> : <IconArrowsDiagonal aria-hidden="true" />}
          </Button>
        </Tooltip>

        <Menu>
          <MenuTrigger render={<Button variant="ghost" size="icon" aria-label="Thread actions" />}>
            <IconDots aria-hidden="true" />
          </MenuTrigger>
          <MenuContent align="end">
            <MenuItem onSelect={toggle}>{resolved ? "Reopen" : "Resolve"}</MenuItem>
          </MenuContent>
        </Menu>
      </div>

      {thread.waitingOn && thread.status === "waiting-on-others" && (
        <p className="px-1.5 text-muted text-xs">
          {thread.waitingOn}
          {thread.waitingUntil && ` Work continues at ${formatTime(thread.waitingUntil)}.`}
        </p>
      )}
    </header>
  )
}
