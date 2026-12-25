import { useSuspenseQuery } from "@tanstack/react-query"
import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldError, FieldLabel } from "@zehin/ui/field"
import { Input } from "@zehin/ui/input"
import { type FormEvent, useState } from "react"
import { api, type Choice, type Project, providers } from "../api"
import { ModelSelect } from "./model-select"

export function ProjectForm({ onCreated }: { onCreated: (project: Project) => void }) {
  const { data } = useSuspenseQuery(providers)
  const start = data.find((provider) => provider.signedIn)?.default ?? null

  const [coordinator, setCoordinator] = useState<Choice | null>(start)
  const [threads, setThreads] = useState<Choice | null>(start)
  const create = api.useMutation("post", "/api/projects", { onSuccess: onCreated })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name"))
    if (!coordinator) return

    create.mutate({ body: { name, coordinator, threads } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <Field name="name">
        <FieldLabel>Project name</FieldLabel>
        <Input required maxLength={80} autoComplete="off" />
        <FieldError match="valueMissing">Enter a name for the project.</FieldError>
      </Field>

      <Field>
        <FieldLabel>Coordinator</FieldLabel>
        <ModelSelect value={coordinator} onChange={(choice) => choice && setCoordinator(choice)} />
        <FieldDescription>The model for the main conversation.</FieldDescription>
      </Field>

      <Field>
        <FieldLabel>Threads</FieldLabel>
        <ModelSelect withAuto value={threads} onChange={setThreads} />
        <FieldDescription>The model for the work that the coordinator delegates.</FieldDescription>
      </Field>

      {create.error && <p className="text-danger">{create.error.detail}</p>}

      <Button
        type="submit"
        variant="primary"
        className="self-start"
        disabled={create.isPending || !coordinator}
        focusableWhenDisabled
      >
        Create project
      </Button>
    </form>
  )
}
