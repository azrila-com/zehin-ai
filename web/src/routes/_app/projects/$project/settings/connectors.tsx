import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, Link } from "@tanstack/react-router"
import { Row } from "@zehin/ui/row"
import { Switch } from "@zehin/ui/switch"
import { accounts, api, connections, connectors } from "../../../../../api"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/connectors")({
  component: ProjectConnectors,
})

function ProjectConnectors() {
  const { project } = Route.useParams()
  const { data: directory } = useSuspenseQuery(connectors)
  const { data: saved } = useSuspenseQuery(accounts)
  const { data: used } = useSuspenseQuery(connections(project))

  const select = api.useMutation("put", "/api/projects/{project}/accounts/{account}")
  const unselect = api.useMutation("delete", "/api/projects/{project}/accounts/{account}")

  function toggle(account: string, selected: boolean) {
    const path = { params: { path: { project, account } } }

    if (selected) return select.mutate(path)
    unselect.mutate(path)
  }

  return (
    <>
      <Heading title="Connectors">
        This project uses only the accounts that you select here. A selected account gives no permission to change
        something.
      </Heading>

      {saved.length === 0 && (
        <p className="text-muted">
          No account is saved yet.{" "}
          <Link to="/settings/connectors" className="underline underline-offset-2">
            Open the MCP Directory
          </Link>
        </p>
      )}

      <ul className="divide-y divide-line border-line border-y">
        {saved.map((account) => (
          <li key={account.id} className="py-2.5">
            <Row
              title={account.name}
              description={directory.find((connector) => connector.name === account.connector)?.label}
            >
              <Switch
                aria-label={`Use ${account.name} in this project`}
                checked={used.accounts.includes(account.id)}
                onCheckedChange={(selected) => toggle(account.id, selected)}
              />
            </Row>
          </li>
        ))}
      </ul>

      {saved.length > 0 && (
        <Link to="/settings/connectors" className="self-start text-muted underline underline-offset-2 hover:text-ink">
          Connect another account
        </Link>
      )}
    </>
  )
}
