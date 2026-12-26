import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { Link, useParams } from "@tanstack/react-router"
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandGroupLabel,
  CommandInput,
  CommandItem,
  CommandList,
} from "@zehin/ui/command"
import { Dialog, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { Kbd, useShortcut } from "@zehin/ui/shortcuts"
import { useState } from "react"
import { inbox, type Project, projects, threads } from "../api"
import { commands } from "../commands"
import { StatusMark, statuses, statusLabel } from "../status"
import { ProjectIcon } from "./project-icon"
import { settings } from "./settings-layout"
import { Dot } from "./sidebar"

const name = "min-w-0 flex-1 truncate"

export function Palette() {
  const [open, setOpen] = useState(false)

  useShortcut("mod+k", () => setOpen(true))

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogContent width="xl" className="mt-[12vh]">
        <DialogTitle className="sr-only">Command menu</DialogTitle>
        {open && <Rows onRun={() => setOpen(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function Rows({ onRun }: { onRun: () => void }) {
  const { project } = useParams({ strict: false })
  const { data: all } = useSuspenseQuery(projects)
  const { data: waiting } = useSuspenseQuery(inbox)
  const [query, setQuery] = useState("")

  const asked = new Set(waiting.map((request) => request.project))
  const rank = (project: Project) => (project.archived ? 2 : asked.has(project.id) ? 0 : 1)
  const listed = all.filter((project) => query || !project.archived).toSorted((a, b) => rank(a) - rank(b))

  return (
    <Command onAction={onRun} onQueryChange={(text) => setQuery(text)}>
      <CommandInput aria-label="Search" placeholder="Search for a project, a thread or an action" />
      <CommandEmpty>Nothing found</CommandEmpty>

      <CommandList>
        <CommandGroup>
          <CommandGroupLabel>Projects</CommandGroupLabel>
          {listed.map((project) => (
            <CommandItem
              key={project.id}
              label={project.name}
              render={<Link to="/projects/$project" params={{ project: project.id }} />}
            >
              <ProjectIcon project={project} />
              <span className={name}>{project.name}</span>
              {asked.has(project.id) && <Dot label="A request waits" />}
            </CommandItem>
          ))}
        </CommandGroup>

        {project && <Threads project={project} all={Boolean(query)} />}

        <CommandGroup>
          <CommandGroupLabel>Actions</CommandGroupLabel>
          {commands().map((command) => (
            <CommandItem key={command.label} label={command.label} onSelect={command.run}>
              <span className={name}>{command.label}</span>
              {command.keys && <Kbd keys={command.keys} />}
            </CommandItem>
          ))}
        </CommandGroup>

        <CommandGroup>
          <CommandGroupLabel>Go to</CommandGroupLabel>
          <CommandItem label="Inbox" render={<Link to="/inbox" />}>
            <span className={name}>Inbox</span>
            <Kbd keys="g then i" />
          </CommandItem>
          {project && (
            <CommandItem render={<Link to="/projects/$project/settings" params={{ project }} />}>
              Project settings
            </CommandItem>
          )}
        </CommandGroup>

        <CommandGroup>
          <CommandGroupLabel>Settings</CommandGroupLabel>
          {settings.map((section) => (
            <CommandItem key={section.to} keywords={["Settings"]} render={<Link to={section.to} />}>
              {section.label}
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </Command>
  )
}

function Threads({ project, all }: { project: string; all: boolean }) {
  const { data = [] } = useQuery(threads(project))

  const listed = data
    .filter((thread) => all || thread.status !== "resolved")
    .toSorted((a, b) => statuses.indexOf(a.status) - statuses.indexOf(b.status))

  if (listed.length === 0) return null

  return (
    <CommandGroup>
      <CommandGroupLabel>Threads</CommandGroupLabel>
      {listed.map((thread) => (
        <CommandItem
          key={thread.id}
          label={thread.name}
          render={<Link to="/projects/$project" params={{ project }} search={{ thread: thread.id }} />}
        >
          <span className={name}>{thread.name}</span>
          <span className="flex shrink-0 items-center gap-1.5 text-muted text-xs">
            <StatusMark status={thread.status} />
            {statusLabel[thread.status]}
          </span>
        </CommandItem>
      ))}
    </CommandGroup>
  )
}
