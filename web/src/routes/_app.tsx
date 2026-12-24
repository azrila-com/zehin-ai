import { createFileRoute, Link, Outlet, redirect, useMatchRoute } from "@tanstack/react-router"
import { Inbox, LayoutList } from "lucide-react"
import { inbox, isSignedOut, projects, session } from "../api"
import { Sidebar } from "../components/sidebar"
import { useEvents } from "../events"

const bar = "flex flex-1 flex-col items-center gap-0.5 py-1.5 text-muted text-xs data-[status=active]:text-ink"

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

  const listed = useMatchRoute()({ to: "/projects" })

  return (
    <div className="flex h-full flex-col md:flex-row">
      <Sidebar className={listed ? "flex min-h-0 flex-1" : "hidden md:flex"} />

      <main className={`min-h-0 min-w-0 flex-1 overflow-auto ${listed ? "hidden md:block" : ""}`}>
        <Outlet />
      </main>

      <nav aria-label="Main" className="flex shrink-0 border-line border-t pb-[env(safe-area-inset-bottom)] md:hidden">
        <Link to="/inbox" className={bar}>
          <Inbox aria-hidden="true" className="size-5" />
          Inbox
        </Link>
        <Link to="/projects" className={bar}>
          <LayoutList aria-hidden="true" className="size-5" />
          Projects
        </Link>
      </nav>
    </div>
  )
}
