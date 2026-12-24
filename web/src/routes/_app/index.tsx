import { createFileRoute, redirect } from "@tanstack/react-router"
import { projects } from "../../api"

export const Route = createFileRoute("/_app/")({
  beforeLoad: async ({ context }) => {
    if (matchMedia("(max-width: 767px)").matches) throw redirect({ to: "/inbox" })

    const all = await context.queryClient.query({ ...projects, staleTime: "static" })
    const first = all.find((project) => !project.archived)

    if (first) throw redirect({ to: "/projects/$project", params: { project: first.id } })
  },
  component: Home,
})

function Home() {
  return (
    <div className="grid h-full place-items-center p-6">
      <p className="text-muted">No projects yet. Choose + beside Projects to create one.</p>
    </div>
  )
}
