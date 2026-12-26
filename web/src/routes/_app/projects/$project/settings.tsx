import { IconArrowLeft } from "@tabler/icons-react"
import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, Link, Outlet } from "@tanstack/react-router"
import { accounts, connections, connectors, projectOf } from "../../../../api"
import { SettingsLayout, sectionLink } from "../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings")({
  loader: ({ context, params }) =>
    Promise.all([
      context.queryClient.query({ ...connectors, staleTime: "static" }),
      context.queryClient.query({ ...accounts, staleTime: "static" }),
      context.queryClient.query({ ...connections(params.project), staleTime: "static" }),
    ]),
  component: ProjectSettings,
})

function ProjectSettings() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const { data: directory } = useSuspenseQuery(connectors)
  const { data: saved } = useSuspenseQuery(accounts)
  const { data: used } = useSuspenseQuery(connections(project))

  const inUse = new Set(
    saved.filter((account) => used.accounts.includes(account.id)).map((account) => account.connector),
  )
  const sections = directory.filter((connector) => connector.resource && inUse.has(connector.name))

  return (
    <SettingsLayout
      title={data.name}
      nav={
        <>
          <Link
            to="/projects/$project"
            params={{ project }}
            className={`${sectionLink} flex items-center gap-1.5`}
            activeOptions={{ exact: true }}
          >
            <IconArrowLeft aria-hidden="true" className="size-4" />
            Chat
          </Link>
          <Link
            to="/projects/$project/settings"
            params={{ project }}
            className={sectionLink}
            activeOptions={{ exact: true }}
          >
            Project
          </Link>
          <Link to="/projects/$project/settings/models" params={{ project }} className={sectionLink}>
            Models
          </Link>
          <Link to="/projects/$project/settings/connectors" params={{ project }} className={sectionLink}>
            Connectors
          </Link>
          {sections.map((connector) => (
            <Link
              key={connector.name}
              to="/projects/$project/settings/resources/$connector"
              params={{ project, connector: connector.name }}
              className={sectionLink}
            >
              {connector.resource}
            </Link>
          ))}
          <Link to="/projects/$project/settings/environment" params={{ project }} className={sectionLink}>
            Environment
          </Link>
          <Link to="/projects/$project/settings/access" params={{ project }} className={sectionLink}>
            Access
          </Link>
          <Link to="/projects/$project/settings/notifications" params={{ project }} className={sectionLink}>
            Notifications
          </Link>
        </>
      }
    >
      <Outlet />
    </SettingsLayout>
  )
}
