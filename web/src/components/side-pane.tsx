import { useNavigate } from "@tanstack/react-router"
import { Resizable } from "@zehin/ui/resizable"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@zehin/ui/tabs"
import { Suspense } from "react"
import { ContextTab } from "./context"
import { TaskList } from "./tasks"
import { ThreadList, ThreadPanel } from "./threads"

export type Tab = "threads" | "tasks" | "context"

type Props = {
  project: string
  tab: Tab
  thread?: string
  wide: boolean
  className: string
  onCollapse: () => Promise<void>
}

export function SidePane({ project, tab, thread, wide, className, onCollapse }: Props) {
  const navigate = useNavigate()

  return (
    <Resizable
      edge="left"
      saveAs="side-pane-width"
      defaultWidth={384}
      minWidth={320}
      reserve={320}
      disabled={wide}
      onCollapse={onCollapse}
      aria-label="Resize the side pane"
      className={`${className} ${wide ? "md:w-full" : ""}`}
    >
      {thread ? (
        <Suspense fallback={<p className="p-4 text-muted">Loading…</p>}>
          <ThreadPanel project={project} thread={thread} wide={wide} />
        </Suspense>
      ) : (
        <Tabs
          value={tab}
          onValueChange={(next) =>
            navigate({ to: "/projects/$project", params: { project }, search: { tab: next as Tab } })
          }
          className="flex-1"
        >
          <TabsList aria-label="Project" className="hidden md:flex">
            <TabsTab value="threads">Threads</TabsTab>
            <TabsTab value="tasks">Tasks</TabsTab>
            <TabsTab value="context">Context</TabsTab>
          </TabsList>

          <Suspense fallback={<p className="p-4 text-muted">Loading…</p>}>
            <TabsPanel value="threads">
              <ThreadList project={project} />
            </TabsPanel>
            <TabsPanel value="tasks">
              <TaskList project={project} />
            </TabsPanel>
            <TabsPanel value="context">
              <ContextTab project={project} />
            </TabsPanel>
          </Suspense>
        </Tabs>
      )}
    </Resizable>
  )
}
