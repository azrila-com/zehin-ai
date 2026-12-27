import { IconInbox, IconListDetails } from "@tabler/icons-react"
import {
  createFileRoute,
  Link,
  Outlet,
  redirect,
  useMatchRoute,
  useNavigate,
  useParams,
  useSearch,
} from "@tanstack/react-router"
import { ImageViewer } from "@zehin/ui/image-viewer"
import { useShortcut } from "@zehin/ui/shortcuts"
import { useRef } from "react"
import { inbox, isSignedOut, projects, session } from "../api"
import { useMessageKeys } from "../components/message"
import { Palette } from "../components/palette"
import { useRequestKeys } from "../components/request-card"
import { useHints } from "../components/shortcuts"
import { Sidebar } from "../components/sidebar"
import { useEvents } from "../events"

const bar =
  "flex flex-1 cursor-default flex-col items-center gap-0.5 py-1.5 text-muted text-xs data-[status=active]:text-ink"

export const Route = createFileRoute("/_app")({
  beforeLoad: async ({ context }) => {
    const { wizard } = await context.queryClient.query({ ...session, staleTime: "static" }).catch((error) => {
      if (isSignedOut(error)) throw redirect({ to: "/sign-in" })
      throw error
    })

    if (wizard !== "done") throw redirect({ to: "/welcome" })
  },
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.query({ ...projects, staleTime: "static" }),
      context.queryClient.query({ ...inbox, staleTime: "static" }),
    ]),
  component: App,
})

function App() {
  useEvents()
  useRequestKeys()
  useMessageKeys()
  useHints()

  const navigate = useNavigate()
  const { project } = useParams({ strict: false })
  const { thread } = useSearch({ strict: false })
  const listed = useMatchRoute()({ to: "/projects" })
  const prefix = useRef(0)

  useShortcut("g", () => {
    prefix.current = Date.now()
  })
  useShortcut("i", () => navigate({ to: "/inbox" }), { when: () => Date.now() - prefix.current < 1500 })
  useShortcut("escape", leave, { allowInInput: true })

  function leave() {
    const focused = document.activeElement

    if (focused instanceof HTMLElement && focused.matches("input, textarea, [data-request]")) return focused.blur()
    if (project && thread) navigate({ to: "/projects/$project", params: { project }, search: { tab: "threads" } })
  }

  return (
    <div className="flex h-full flex-col md:flex-row">
      <Sidebar wide={Boolean(listed)} className={listed ? "flex min-h-0 flex-1" : "hidden md:flex"} />

      <main className={`min-h-0 min-w-0 flex-1 overflow-auto ${listed ? "hidden md:block" : ""}`}>
        <Outlet />
      </main>

      <nav aria-label="Main" className="flex shrink-0 border-line border-t pb-[env(safe-area-inset-bottom)] md:hidden">
        <Link to="/inbox" className={bar}>
          <IconInbox aria-hidden="true" className="size-5" />
          Inbox
        </Link>
        <Link to="/projects" className={bar}>
          <IconListDetails aria-hidden="true" className="size-5" />
          Projects
        </Link>
      </nav>

      <Palette />
      <ImageViewer />
    </div>
  )
}
