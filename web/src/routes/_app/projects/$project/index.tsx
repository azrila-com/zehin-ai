import { IconLayoutSidebarRight, IconSettings } from "@tabler/icons-react"
import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { SegmentedControl } from "@zehin/ui/segmented-control"
import { Tooltip } from "@zehin/ui/tooltip"
import { useState } from "react"
import { chat, projectOf } from "../../../../api"
import { useCommand } from "../../../../commands"
import { Chat } from "../../../../components/chat"
import { ProjectIcon } from "../../../../components/project-icon"
import { SidePane, type Tab } from "../../../../components/side-pane"

type View = Tab | "chat"
type Search = { tab?: Tab; thread?: string; wide?: boolean }

const tabs: Tab[] = ["threads", "tasks", "context"]

const views: { value: View; label: string }[] = [
  { value: "chat", label: "Chat" },
  { value: "threads", label: "Threads" },
  { value: "tasks", label: "Tasks" },
  { value: "context", label: "Context" },
]

export const Route = createFileRoute("/_app/projects/$project/")({
  validateSearch: (search: Record<string, unknown>): Search => ({
    tab: tabs.find((tab) => tab === search.tab),
    thread: typeof search.thread === "string" ? search.thread : undefined,
    wide: search.wide === true || undefined,
  }),
  loader: ({ context, params }) => context.queryClient.query({ ...chat(params.project), staleTime: "static" }),
  component: ProjectScreen,
})

function ProjectScreen() {
  const { project } = Route.useParams()
  const { tab, thread, wide } = Route.useSearch()
  const navigate = useNavigate()
  const { data } = useSuspenseQuery(projectOf(project))
  const { data: conversation } = useSuspenseQuery(chat(project))
  const [closed, setClosed] = useState(false)

  const beside = Boolean(tab || thread)
  const waits = conversation.threads.some((candidate) => candidate.status === "waiting-on-you")
  const full = Boolean(thread && wide)
  const pane = closed ? "Open the side pane" : "Close the side pane"
  const toggle = () => setClosed(!closed)

  useCommand(pane, toggle, "mod+i")

  async function collapse() {
    setClosed(true)
    if (thread) await navigate({ to: "/projects/$project", params: { project } })
  }

  return (
    <div className="flex h-full min-w-0 flex-col">
      <header className="flex h-11 shrink-0 items-center gap-1 border-line border-b px-4">
        <h1 className="flex min-w-0 flex-1 items-center gap-2 font-semibold">
          <ProjectIcon project={data} />
          <span className="truncate">{data.name}</span>
        </h1>

        <Tooltip text="Project settings">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Project settings"
            render={<Link to="/projects/$project/settings" params={{ project }} />}
          >
            <IconSettings aria-hidden="true" />
          </Button>
        </Tooltip>
        <Tooltip text={pane} shortcut="mod+i">
          <Button
            variant="ghost"
            size="icon"
            aria-label="Side pane"
            aria-pressed={!closed}
            className="relative max-md:hidden"
            onClick={toggle}
          >
            <IconLayoutSidebarRight aria-hidden="true" />
            {waits && <span className="absolute top-1 right-1 size-1.5 rounded-full bg-accent" />}
          </Button>
        </Tooltip>
      </header>

      {!thread && (
        <SegmentedControl
          aria-label="Part of the project"
          className="m-2 md:hidden"
          items={views}
          value={tab ?? "chat"}
          onValueChange={(view) =>
            navigate({
              to: "/projects/$project",
              params: { project },
              search: { tab: view === "chat" ? undefined : view },
            })
          }
        />
      )}

      <div className="flex min-h-0 flex-1">
        <section className={`min-w-0 flex-1 flex-col ${beside ? "hidden" : "flex"} ${full ? "md:hidden" : "md:flex"}`}>
          <Chat project={project} />
        </section>

        {(!closed || thread) && (
          <SidePane
            project={project}
            tab={tab ?? "threads"}
            thread={thread}
            wide={full}
            className={`h-full min-h-0 w-full shrink-0 flex-col ${beside ? "flex" : "hidden md:flex"}`}
            onCollapse={collapse}
          />
        )}
      </div>
    </div>
  )
}
