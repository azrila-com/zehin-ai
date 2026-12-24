import { useSuspenseQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Field, FieldLabel } from "@zehin/ui/field"
import { Select } from "@zehin/ui/select"
import { type FormEvent, useState } from "react"
import { api, type Combination, providers } from "../api"
import { capitalize } from "../time"

export function CombinationForm({ onSaved }: { onSaved?: (combination: Combination) => void }) {
  const { data } = useSuspenseQuery(providers)
  const ready = data.filter((provider) => provider.signedIn)

  const [choice, setChoice] = useState({ provider: ready[0]?.name as string | undefined, model: "", effort: "" })
  const save = api.useMutation("post", "/api/combinations", { onSuccess: onSaved })

  const provider = ready.find((candidate) => candidate.name === choice.provider)
  const model = provider?.models.find((candidate) => candidate.id === choice.model) ?? provider?.models[0]
  const effort = model?.efforts.includes(choice.effort) ? choice.effort : model?.efforts[0]

  if (!provider || !model || !effort) {
    return (
      <p className="text-muted">
        Install a provider and sign in to it first, in{" "}
        <Link to="/settings/providers" className="underline underline-offset-2">
          Settings → Providers
        </Link>
        .
      </p>
    )
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    event.stopPropagation()

    if (provider && model && effort) save.mutate({ body: { provider: provider.name, model: model.id, effort } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <div className="grid gap-3 sm:grid-cols-3">
        <Field>
          <FieldLabel>Provider</FieldLabel>
          <Select
            items={ready.map((candidate) => ({ value: candidate.name, label: candidate.label }))}
            value={provider.name}
            onValueChange={(value) => value && setChoice({ provider: value, model: "", effort: "" })}
          />
        </Field>
        <Field>
          <FieldLabel>Model</FieldLabel>
          <Select
            items={provider.models.map((candidate) => ({ value: candidate.id, label: candidate.name }))}
            value={model.id}
            onValueChange={(value) => value && setChoice({ ...choice, model: value })}
          />
        </Field>
        <Field>
          <FieldLabel>Effort</FieldLabel>
          <Select
            items={model.efforts.map((level) => ({ value: level, label: capitalize(level) }))}
            value={effort}
            onValueChange={(value) => value && setChoice({ ...choice, effort: value })}
          />
        </Field>
      </div>

      {save.error && <p className="text-danger">{save.error.detail}</p>}

      <Button type="submit" variant="primary" className="self-start" disabled={save.isPending} focusableWhenDisabled>
        Save combination
      </Button>
    </form>
  )
}
