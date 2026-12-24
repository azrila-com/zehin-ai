import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { access, api } from "../../../../../api"
import { Heading } from "../../../../../components/settings-layout"
import { formatDate } from "../../../../../time"

export const Route = createFileRoute("/_app/projects/$project/settings/access")({
  loader: ({ context, params }) => context.queryClient.query({ ...access(params.project), staleTime: "static" }),
  component: Access,
})

function Access() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(access(project))
  const remove = api.useMutation("delete", "/api/projects/{project}/access")

  return (
    <>
      <Heading title="Access">
        The saved permissions of this project. A permission is saved only from a request. After you remove one, the next
        call of that tool asks again.
      </Heading>

      {data.length === 0 && <p className="text-muted">No permission is saved. Every write tool asks first.</p>}

      <ul className="divide-y divide-line border-line border-y empty:hidden">
        {data.map((entry) => (
          <li key={entry.connector + entry.tool} className="flex items-center gap-3 py-2.5">
            <div className="min-w-0 flex-1">
              <p className="truncate font-medium">{entry.tool.replaceAll("_", " ")}</p>
              <p className="truncate text-muted">
                {entry.label} · Saved {formatDate(entry.at)}
              </p>
            </div>
            <Button
              size="sm"
              onClick={() =>
                remove.mutate({
                  params: { path: { project }, query: { connector: entry.connector, tool: entry.tool } },
                })
              }
            >
              Remove
            </Button>
          </li>
        ))}
      </ul>
    </>
  )
}
