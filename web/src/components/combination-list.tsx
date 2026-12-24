import { useSuspenseQuery } from "@tanstack/react-query"
import { Button } from "@zehin/ui/button"
import { api, type Combination, combinations } from "../api"

export function CombinationList() {
  const { data } = useSuspenseQuery(combinations)

  if (data.length === 0) return <p className="text-muted">No combinations yet.</p>

  return (
    <ul className="divide-y divide-line border-line border-y">
      {data.map((combination) => (
        <Row key={combination.id} combination={combination} />
      ))}
    </ul>
  )
}

function Row({ combination }: { combination: Combination }) {
  const remove = api.useMutation("delete", "/api/combinations/{id}")

  return (
    <li className="flex flex-col gap-1 py-2">
      <div className="flex items-center gap-3">
        <span className="min-w-0 flex-1 truncate">{combination.name}</span>
        <Button size="sm" onClick={() => remove.mutateAsync({ params: { path: { id: combination.id } } })}>
          Delete
        </Button>
      </div>
      {remove.error && <p className="text-danger">{remove.error.detail}</p>}
    </li>
  )
}
