import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { version } from "../../../api"
import { CopyButton } from "../../../components/markdown"
import { Heading } from "../../../components/settings-layout"

export const Route = createFileRoute("/_app/settings/updates")({
  loader: ({ context }) => context.queryClient.query(version),
  component: Updates,
})

function Updates() {
  const { data } = useSuspenseQuery(version)
  const { latest } = data

  return (
    <>
      <Heading title="Updates">
        Zehin AI asks GitHub for the newest version. Nothing updates without your action.
      </Heading>

      {latest?.version === data.version ? (
        <p>This server runs version {data.version}. It is the newest version.</p>
      ) : (
        <>
          {latest ? (
            <p>
              Version {latest.version} is available. This server runs version {data.version}.{" "}
              <a href={latest.notes} target="_blank" rel="noreferrer" className="underline underline-offset-2">
                See what is new
              </a>
            </p>
          ) : (
            <p>This server runs version {data.version}. Zehin AI could not check for a newer version.</p>
          )}

          <div className="flex flex-col gap-1">
            <p className="text-muted">
              {latest ? "Run this command on the server:" : "This command installs the newest version on the server:"}
            </p>
            <div className="flex items-center gap-2 rounded-lg border border-line bg-surface py-1 pr-1 pl-3">
              <code className="min-w-0 flex-1 wrap-anywhere py-1 text-xs">{data.command}</code>
              <CopyButton label="Copy the command" read={() => data.command} />
            </div>
          </div>
        </>
      )}
    </>
  )
}
