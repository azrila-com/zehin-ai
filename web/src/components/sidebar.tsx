import { IconInbox, IconPlus } from "@tabler/icons-react"
import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Dialog, DialogContent, DialogTitle, DialogTrigger } from "@zehin/ui/dialog"
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@zehin/ui/menu"
import { Resizable } from "@zehin/ui/resizable"
import { Kbd } from "@zehin/ui/shortcuts"
import { Tooltip } from "@zehin/ui/tooltip"
import { useState } from "react"
import { inbox, type Project, projects, version } from "../api"
import { useCommand } from "../commands"
import { useSignOut } from "../session"
import { updateFor } from "../updates"
import { ProjectForm } from "./project-form"
import { ProjectIcon } from "./project-icon"
import { Shortcuts } from "./shortcuts"

const item =
  "flex cursor-default items-center gap-2 rounded-md px-2 py-1 text-muted hover:bg-hover data-[status=active]:bg-hover data-[status=active]:text-ink"

export function Sidebar({ wide, className }: { wide: boolean; className: string }) {
  const { data } = useSuspenseQuery(projects)
  const { data: waiting } = useSuspenseQuery(inbox)
  const asked = new Set(waiting.map((request) => request.project))

  const active = data.filter((project) => !project.archived)
  const archived = data.filter((project) => project.archived)

  return (
    <Resizable
      edge="right"
      saveAs="sidebar-width"
      defaultWidth={240}
      minWidth={192}
      maxWidth={384}
      reserve={704}
      disabled={wide}
      aria-label="Resize the sidebar"
      className={`shrink-0 flex-col gap-1 p-2 ${className}`}
    >
      <Link to="/" className="cursor-default px-2 py-1 font-semibold">
        Zehin AI
      </Link>

      <nav className="flex min-h-0 flex-1 flex-col gap-0.5 overflow-auto">
        <Link to="/inbox" className={item}>
          <IconInbox aria-hidden="true" className="size-4" />
          <span className="flex-1">Inbox</span>
          {waiting.length > 0 && <span className="text-accent text-xs tabular-nums">{waiting.length}</span>}
        </Link>

        <div className="flex items-center justify-between pt-3 pl-2 text-muted text-xs">
          <span>Projects</span>
          <NewProject />
        </div>
        {active.map((project) => (
          <ProjectLink key={project.id} project={project} asked={asked.has(project.id)} />
        ))}

        {archived.length > 0 && <p className="px-2 pt-3 pb-1 text-muted text-xs">Archived</p>}
        {archived.map((project) => (
          <ProjectLink key={project.id} project={project} asked={false} />
        ))}
      </nav>

      <ProfileMenu />
    </Resizable>
  )
}

function ProjectLink({ project, asked }: { project: Project; asked: boolean }) {
  return (
    <Link to="/projects/$project" params={{ project: project.id }} className={item}>
      <ProjectIcon project={project} />
      <span className="min-w-0 flex-1 truncate">{project.name}</span>
      {asked && <Dot label="A request waits" />}
    </Link>
  )
}

function NewProject() {
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)

  useCommand("New project", () => setOpen(true))

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <Tooltip text="New project">
        <DialogTrigger render={<Button variant="ghost" size="icon" aria-label="New project" />}>
          <IconPlus aria-hidden="true" />
        </DialogTrigger>
      </Tooltip>
      <DialogContent initialFocus="input">
        <DialogTitle>New project</DialogTitle>
        {open && (
          <ProjectForm
            onCreated={(project) => {
              setOpen(false)
              navigate({ to: "/projects/$project", params: { project: project.id } })
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function ProfileMenu() {
  const signOut = useSignOut()
  const update = updateFor(useQuery(version).data)
  const [help, setHelp] = useState(false)

  const showHelp = () => setHelp(true)
  const leave = () => signOut.mutateAsync({})

  useCommand("Keyboard shortcuts", showHelp, "?")
  useCommand("Sign out", leave)

  return (
    <>
      <Menu>
        <MenuTrigger render={<Button variant="ghost" size="sm" className="min-w-0 justify-start" />}>
          <span className="min-w-0 flex-1 truncate text-left">{location.host}</span>
          {update && <Dot label="An update is available" />}
        </MenuTrigger>
        <MenuContent side="top" align="start">
          {update && (
            <MenuItem render={<Link to="/settings/updates" />}>Version {update.version} is available</MenuItem>
          )}
          <MenuItem render={<Link to="/settings/providers" />}>Settings</MenuItem>
          <MenuItem onSelect={showHelp}>
            <span className="flex-1">Keyboard shortcuts</span>
            <Kbd keys="?" />
          </MenuItem>
          <MenuSeparator />
          <MenuItem onSelect={leave}>Sign out</MenuItem>
        </MenuContent>
      </Menu>

      <Shortcuts open={help} onOpenChange={setHelp} />
    </>
  )
}

export function Dot({ label }: { label: string }) {
  return <span role="img" aria-label={label} className="size-1.5 shrink-0 rounded-full bg-accent" />
}
