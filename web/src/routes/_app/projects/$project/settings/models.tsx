import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { api, projectOf } from "../../../../../api"
import { auto, CombinationSelect } from "../../../../../components/combination-select"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/models")({
  component: Models,
})

function Models() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const save = api.useMutation("put", "/api/projects/{project}/models")

  function choose(coordinator: string, threads: string | null) {
    save.mutate({ params: { path: { project } }, body: { coordinator, threads } })
  }

  return (
    <>
      <Heading title="Models">Each role uses one saved combination. You can change one without the other.</Heading>

      <Field>
        <FieldLabel>Coordinator</FieldLabel>
        <CombinationSelect value={data.coordinator} onChange={(value) => choose(value, data.threads)} />
        <FieldDescription>The combination for the main conversation.</FieldDescription>
      </Field>

      <Field>
        <FieldLabel>Threads</FieldLabel>
        <CombinationSelect
          withAuto
          value={data.threads ?? auto}
          onChange={(value) => choose(data.coordinator, value === auto ? null : value)}
        />
        <FieldDescription>The combination for the work that the coordinator delegates.</FieldDescription>
      </Field>

      {save.error && <p className="text-danger">{save.error.detail}</p>}
    </>
  )
}
