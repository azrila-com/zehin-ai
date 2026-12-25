import { useSuspenseQuery } from "@tanstack/react-query"
import { Select } from "@zehin/ui/select"
import { type Choice, providers } from "../api"
import { capitalize } from "../time"

const auto = "auto"

type Props = {
  value: Choice | null
  onChange: (value: Choice | null) => void
  withAuto?: boolean
  compact?: boolean
  "aria-label"?: string
}

export function ModelSelect({ value, onChange, withAuto, compact, "aria-label": label }: Props) {
  const { data } = useSuspenseQuery(providers)

  const usable = data.filter((provider) => provider.signedIn || provider.name === value?.provider)
  const model = usable
    .find((provider) => provider.name === value?.provider)
    ?.models.find((candidate) => candidate.id === value?.model)

  const unset = withAuto ? auto : null

  function pick(key: string | null) {
    if (key === auto) return onChange(null)

    const [name, id] = (key ?? "").split("/")
    const provider = usable.find((candidate) => candidate.name === name)
    const next = provider?.models.find((candidate) => candidate.id === id)
    if (!provider || !next) return

    const wanted = value?.effort ?? provider.default.effort
    const effort = next.efforts.includes(wanted) ? wanted : next.efforts[0]

    onChange({ provider: provider.name, model: next.id, effort })
  }

  return (
    <div className={compact ? "flex min-w-0 items-center" : "flex gap-2"}>
      <Select
        aria-label={label}
        compact={compact}
        className={compact ? "min-w-0" : "min-w-0 flex-1"}
        items={withAuto ? [{ value: auto, label: "Let the coordinator choose" }] : []}
        groups={usable.map((provider) => ({
          label: provider.label,
          items: provider.models.map((entry) => ({ value: `${provider.name}/${entry.id}`, label: entry.name })),
        }))}
        value={value ? `${value.provider}/${value.model}` : unset}
        placeholder="Choose a model"
        onValueChange={pick}
      />

      {value && model && (
        <Select
          aria-label="Effort"
          compact={compact}
          className={compact ? "shrink-0" : "max-w-32 shrink-0"}
          items={model.efforts.map((level) => ({ value: level, label: capitalize(level) }))}
          value={value.effort}
          onValueChange={(effort) => effort && onChange({ ...value, effort })}
        />
      )}
    </div>
  )
}
