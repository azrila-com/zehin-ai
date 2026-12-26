import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, Link } from "@tanstack/react-router"
import { useEffect } from "react"
import { inbox, projects, type Request, threads } from "../../api"
import { ProjectIcon } from "../../components/project-icon"
import { RequestCard, step } from "../../components/request-card"

export const Route = createFileRoute("/_app/inbox")({
  component: InboxScreen,
})

function InboxScreen() {
  const { data } = useSuspenseQuery(inbox)
  const { data: all } = useSuspenseQuery(projects)
  const asking = all.filter((project) => data.some((request) => request.project === project.id))

  useEffect(() => {
    if (matchMedia("(pointer: fine)").matches) step(1, null)
  }, [])

  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-4 md:p-6">
      <h1 className="font-semibold">Inbox</h1>

      {asking.length === 0 && <p className="text-muted">No request waits for your answer.</p>}

      {asking.map((project) => (
        <section key={project.id} className="flex flex-col gap-2">
          <h2>
            <Link
              to="/projects/$project"
              params={{ project: project.id }}
              className="inline-flex items-center gap-1.5 text-muted text-xs hover:text-ink hover:underline"
            >
              <ProjectIcon project={project} />
              {project.name}
            </Link>
          </h2>
          <Requests project={project.id} requests={data.filter((request) => request.project === project.id)} />
        </section>
      ))}
    </div>
  )
}

function Requests({ project, requests }: { project: string; requests: Request[] }) {
  const { data = [] } = useQuery(threads(project))
  const names = new Map(data.map((thread) => [thread.id, thread.name]))

  return (
    <ul className="divide-y divide-line rounded-xl border border-line bg-surface [&>li:last-child]:rounded-b-xl">
      {requests.map((request) => (
        <RequestCard key={request.id} request={request} thread={names.get(request.thread ?? "")} />
      ))}
    </ul>
  )
}
