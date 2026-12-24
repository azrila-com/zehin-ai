import { useSuspenseQuery } from "@tanstack/react-query"
import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldError, FieldLabel } from "@zehin/ui/field"
import { Input } from "@zehin/ui/input"
import { type FormEvent, useState } from "react"
import { api, combinations, type Project } from "../api"
import { auto, CombinationSelect } from "./combination-select"

export function ProjectForm({ onCreated }: { onCreated: (project: Project) => void }) {
  const { data } = useSuspenseQuery(combinations)
  const [coordinator, setCoordinator] = useState<string | null>(data[0]?.id ?? null)
  const [threads, setThreads] = useState<string | null>(data[0]?.id ?? null)
  const create = api.useMutation("post", "/api/projects", { onSuccess: onCreated })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name"))
    if (!coordinator || !threads) return

    create.mutate({ body: { name, coordinator, threads: threads === auto ? null : threads } })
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
        <CombinationSelect value={coordinator} onChange={setCoordinator} />
        <FieldDescription>The combination for the main conversation.</FieldDescription>
      </Field>

      <Field>
        <FieldLabel>Threads</FieldLabel>
        <CombinationSelect value={threads} onChange={setThreads} withAuto />
        <FieldDescription>The combination for the work that the coordinator delegates.</FieldDescription>
      </Field>

      {create.error && <p className="text-danger">{create.error.detail}</p>}

      <Button
        type="submit"
        variant="primary"
        className="self-start"
        disabled={create.isPending || !coordinator || !threads}
        focusableWhenDisabled
      >
        Create project
      </Button>
    </form>
  )
}
