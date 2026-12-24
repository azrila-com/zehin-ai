import { useNavigate } from "@tanstack/react-router"
import { Tabs, TabsList, TabsPanel, TabsTab } from "@zehin/ui/tabs"
import { Suspense } from "react"
import { ContextTab } from "./context"
import { TaskList } from "./tasks"
import { ThreadList, ThreadPanel } from "./threads"

export type Tab = "threads" | "tasks" | "context"

type Props = { project: string; tab: Tab; thread?: string; wide: boolean; className: string }

export function SidePane({ project, tab, thread, wide, className }: Props) {
  const navigate = useNavigate()

  if (thread) {
    return (
      <aside className={`${className} ${wide ? "md:w-full" : ""}`}>
        <Suspense fallback={<p className="p-4 text-muted">Loading…</p>}>
          <ThreadPanel project={project} thread={thread} wide={wide} />
        </Suspense>
      </aside>
    )
  }

  return (
    <Tabs
      value={tab}
      onValueChange={(next) =>
        navigate({ to: "/projects/$project", params: { project }, search: { tab: next as Tab } })
      }
      className={className}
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
  )
}
