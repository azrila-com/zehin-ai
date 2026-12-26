import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { useState } from "react"
import { type Release, version } from "../../../api"
import { CopyButton } from "../../../components/markdown"
import { Heading } from "../../../components/settings-layout"
import { desktopVersion, onMac, updateDesktop } from "../../../updates"

export const Route = createFileRoute("/_app/settings/updates")({
  loader: ({ context }) => context.queryClient.query(version),
  component: Updates,
})

function Updates() {
  const { data } = useSuspenseQuery(version)

  return (
    <>
      <Heading title="Updates">
        Zehin AI asks GitHub for the newest version. Nothing updates without your action.
      </Heading>

      <Part
        title="Server"
        subject="This server"
        running={data.version}
        latest={data.latest}
        place="on the server"
        command={data.command}
      />

      {desktopVersion && (
        <Part
          title="Desktop app"
          subject="This app"
          running={desktopVersion}
          latest={data.latest}
          place="in Terminal on this Mac"
          command={data.desktop}
          update={updateDesktop}
        />
      )}

      {!desktopVersion && onMac && (
        <section className="flex flex-col gap-2">
          <h3 className="font-medium">Desktop app</h3>
          <p>Zehin AI has a desktop app for macOS.</p>
          <Command label="Run this command in Terminal on your Mac:" text={data.desktop} />
        </section>
      )}
    </>
  )
}

function Part({
  title,
  subject,
  running,
  latest,
  place,
  command,
  update,
}: {
  title: string
  subject: string
  running: string
  latest: Release | null
  place: string
  command: string
  update?: () => Promise<void>
}) {
  const [problem, setProblem] = useState("")
  const current = latest?.version === running
  const automatic = update && latest && !problem

  return (
    <section className="flex flex-col gap-2">
      <h3 className="font-medium">{title}</h3>

      <p>
        {subject} runs version {running}. <State current={current} latest={latest} />
      </p>

      {!current && automatic && (
        <Button
          variant="primary"
          className="self-start"
          onClick={() => update().catch((reason) => setProblem(String(reason)))}
        >
          Update and restart
        </Button>
      )}

      {problem && <p className="text-danger">{problem}</p>}

      {!current && !automatic && (
        <Command
          label={latest ? `Run this command ${place}:` : `To install the newest version, run this command ${place}:`}
          text={command}
        />
      )}
    </section>
  )
}

function State({ current, latest }: { current: boolean; latest: Release | null }) {
  if (current) return "It is the newest version."
  if (!latest) return "Zehin AI could not check for a newer version."

  return (
    <>
      Version {latest.version} is available.{" "}
      <a href={latest.notes} target="_blank" rel="noreferrer" className="underline underline-offset-2">
        See what is new
      </a>
    </>
  )
}

function Command({ label, text }: { label: string; text: string }) {
  return (
    <div className="flex flex-col gap-1">
      <p className="text-muted">{label}</p>
      <div className="flex items-center gap-2 rounded-lg border border-line bg-surface py-1 pr-1 pl-3">
        <code className="min-w-0 flex-1 wrap-anywhere py-1 text-xs">{text}</code>
        <CopyButton label="Copy the command" read={() => text} />
      </div>
    </div>
  )
}
