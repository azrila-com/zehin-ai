import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { api, type Choice, projectOf } from "../../../../../api"
import { ModelSelect } from "../../../../../components/model-select"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/models")({
  component: Models,
})

function Models() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const save = api.useMutation("put", "/api/projects/{project}/models")

  function choose(coordinator: Choice, threads: Choice | null) {
    save.mutate({ params: { path: { project } }, body: { coordinator, threads } })
  }

  return (
    <>
      <Heading title="Models">
        Each role runs on a model and an effort level. You can change one without the other.
      </Heading>

      <Field>
        <FieldLabel>Coordinator</FieldLabel>
        <ModelSelect value={data.coordinator} onChange={(choice) => choice && choose(choice, data.threads)} />
        <FieldDescription>The model for the main conversation.</FieldDescription>
      </Field>

      <Field>
        <FieldLabel>Threads</FieldLabel>
        <ModelSelect withAuto value={data.threads} onChange={(choice) => choose(data.coordinator, choice)} />
        <FieldDescription>The model for the work that the coordinator delegates.</FieldDescription>
      </Field>

      {save.error && <p className="text-danger">{save.error.detail}</p>}
    </>
  )
}
