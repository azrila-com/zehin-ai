import { createFileRoute } from "@tanstack/react-router"

export const Route = createFileRoute("/_app/projects/")({
  component: () => <p className="hidden p-6 text-muted md:block">Choose a project in the sidebar.</p>,
})
