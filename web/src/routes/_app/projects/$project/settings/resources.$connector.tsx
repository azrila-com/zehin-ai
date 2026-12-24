import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Input } from "@zehin/ui/input"
import { useDeferredValue, useState } from "react"
import { type Account, accounts, api, connections, connectors } from "../../../../../api"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/resources/$connector")({
  component: Resources,
})

function Resources() {
  const { project, connector } = Route.useParams()
  const { data: directory } = useSuspenseQuery(connectors)
  const { data: saved } = useSuspenseQuery(accounts)
  const { data: used } = useSuspenseQuery(connections(project))

  const declared = directory.find((candidate) => candidate.name === connector)
  const selected = saved.filter((account) => account.connector === connector && used.accounts.includes(account.id))

  return (
    <>
      <Heading title={declared?.resource ?? ""}>
        Only the selected {declared?.resource?.toLowerCase()} can be read, changed or offered under @ in this project.
      </Heading>

      {selected.length === 0 && (
        <p className="text-muted">Select a {declared?.label} account for this project under Connectors first.</p>
      )}

      {selected.map((account) => (
        <AccountResources key={account.id} project={project} account={account} />
      ))}
    </>
  )
}

function AccountResources({ project, account }: { project: string; account: Account }) {
  const { data: used } = useSuspenseQuery(connections(project))
  const [search, setSearch] = useState("")
  const query = useDeferredValue(search)

  const available = useQuery(
    api.queryOptions("get", "/api/projects/{project}/accounts/{account}/resources", {
      params: { path: { project, account: account.id }, query: { search: query } },
    }),
  )
  const select = api.useMutation("put", "/api/projects/{project}/resources")
  const unselect = api.useMutation("delete", "/api/projects/{project}/resources")

  const mine = used.resources.filter((resource) => resource.account === account.id)
  const taken = new Set(mine.map((resource) => resource.resource))

  return (
    <section className="flex flex-col gap-2">
      <h3 className="font-medium">{account.name}</h3>

      {mine.length === 0 && (
        <p className="text-muted">Nothing is selected. The project can use nothing of this account.</p>
      )}

      <ul className="divide-y divide-line">
        {mine.map((resource) => (
          <li key={resource.resource} className="flex items-center gap-2 py-1.5">
            <span className="min-w-0 flex-1 truncate">{resource.label}</span>
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                unselect.mutate({
                  params: { path: { project }, query: { account: account.id, resource: resource.resource } },
                })
              }
            >
              Remove
            </Button>
          </li>
        ))}
      </ul>

      <Input
        aria-label={`Search in ${account.name}`}
        placeholder="Search to add"
        value={search}
        onChange={(event) => setSearch(event.currentTarget.value)}
      />

      {available.error && <p className="text-danger">{available.error.detail}</p>}

      <ul className="divide-y divide-line">
        {available.data
          ?.filter((item) => !taken.has(item.id))
          .map((item) => (
            <li key={item.id} className="flex items-center gap-2 py-1.5">
              <span className="min-w-0 flex-1 truncate">{item.label}</span>
              <Button
                size="sm"
                onClick={() =>
                  select.mutate({
                    params: { path: { project } },
                    body: { account: account.id, resource: item.id, label: item.label },
                  })
                }
              >
                Select
              </Button>
            </li>
          ))}
      </ul>
    </section>
  )
}
