import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Switch } from "@zehin/ui/switch"
import { push } from "../../../../../alerts"
import { api, type Project, projectOf } from "../../../../../api"
import { DeviceAlerts } from "../../../../../components/device-alerts"
import { Heading } from "../../../../../components/settings-layout"

type Event = keyof Project["notifications"]

const events: { name: Event; label: string }[] = [
  { name: "requests", label: "A request needs your answer" },
  { name: "problems", label: "A problem needs attention" },
  { name: "resolved", label: "A thread is resolved" },
]

export const Route = createFileRoute("/_app/projects/$project/settings/notifications")({
  loader: ({ context }) => context.queryClient.query({ ...push, staleTime: "static" }),
  component: Notifications,
})

function Notifications() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const save = api.useMutation("put", "/api/projects/{project}/notifications")

  return (
    <>
      <Heading title="Notifications">
        Choose which events of this project alert you. A notification draws attention. It never approves something.
      </Heading>

      <ul className="divide-y divide-line border-line border-y">
        {events.map((event) => (
          <li key={event.name} className="flex items-center gap-3 py-2.5">
            <span className="flex-1">{event.label}</span>
            <Switch
              aria-label={event.label}
              checked={data.notifications[event.name]}
              onCheckedChange={(on) =>
                save.mutate({ params: { path: { project } }, body: { ...data.notifications, [event.name]: on } })
              }
            />
          </li>
        ))}
      </ul>

      <Heading title="This device" />
      <DeviceAlerts />
    </>
  )
}
