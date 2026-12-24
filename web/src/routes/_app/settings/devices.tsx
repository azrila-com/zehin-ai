import { useQueryClient, useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Badge } from "@zehin/ui/badge"
import { Button } from "@zehin/ui/button"
import { Row } from "@zehin/ui/row"
import { api, type Device, devices } from "../../../api"
import { useSignOut } from "../../../session"
import { formatAgo, formatDate } from "../../../time"

export const Route = createFileRoute("/_app/settings/devices")({
  loader: ({ context }) => context.queryClient.query({ ...devices, staleTime: "static" }),
  component: Devices,
})

function Devices() {
  const { data } = useSuspenseQuery(devices)

  return (
    <div className="flex flex-col gap-4">
      <div>
        <h2 className="font-semibold">Devices</h2>
        <p className="text-muted">
          Each browser, phone and desktop app signs in one time. A device stays signed in until you sign it out.
        </p>
      </div>

      <ul className="divide-y divide-line border-line border-y">
        {data.map((device) => (
          <DeviceRow key={device.id} device={device} />
        ))}
      </ul>
    </div>
  )
}

function DeviceRow({ device }: { device: Device }) {
  const queryClient = useQueryClient()
  const signOutThis = useSignOut()
  const signOutOther = api.useMutation("delete", "/api/devices/{id}", {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: devices.queryKey }),
  })

  function signOut() {
    if (device.current) return signOutThis.mutateAsync({})

    return signOutOther.mutateAsync({ params: { path: { id: device.id } } })
  }

  return (
    <li className="py-2.5">
      <Row
        title={device.name}
        description={`Signed in ${formatDate(device.signedInAt)} · Active ${formatAgo(device.lastSeenAt)}`}
      >
        {device.current && <Badge>This device</Badge>}
        <Button size="sm" onClick={signOut}>
          Sign out
        </Button>
      </Row>
    </li>
  )
}
