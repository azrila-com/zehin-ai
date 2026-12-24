import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { Select } from "@zehin/ui/select"
import { api, messageOf, session } from "../../../api"
import { Heading } from "../../../components/settings-layout"

const zones = Intl.supportedValuesOf("timeZone").map((zone) => ({ value: zone, label: zone.replaceAll("_", " ") }))

export const Route = createFileRoute("/_app/settings/profile")({
  component: Profile,
})

function Profile() {
  const { data } = useSuspenseQuery(session)
  const save = api.useMutation("put", "/api/time-zone")

  return (
    <>
      <Heading title="Profile">One server belongs to one person.</Heading>

      <Field>
        <FieldLabel>Time zone</FieldLabel>
        <Select
          items={
            zones.some((zone) => zone.value === data.timeZone)
              ? zones
              : [{ value: data.timeZone, label: data.timeZone }, ...zones]
          }
          value={data.timeZone}
          onValueChange={(timeZone) => timeZone && save.mutate({ body: { timeZone } })}
        />
        <FieldDescription>Every timed task runs in this time zone.</FieldDescription>
      </Field>

      {save.error && <p className="text-danger">{messageOf(save.error)}</p>}
    </>
  )
}
