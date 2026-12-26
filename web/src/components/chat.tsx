import { useSuspenseQuery } from "@tanstack/react-query"
import { createScrollAreaController, ScrollArea } from "@zehin/ui/scroll-area"
import { Kbd } from "@zehin/ui/shortcuts"
import { useState } from "react"
import { api, chat, projectOf, type Request } from "../api"
import { Composer } from "./composer"
import { DraftProvider } from "./draft"
import { ModelSelect } from "./model-select"
import { Timeline } from "./timeline"

export function Chat({ project }: { project: string }) {
  const { data } = useSuspenseQuery(chat(project))
  const [scroll] = useState(createScrollAreaController)
  const waiting = data.requests.filter((request) => request.state === "open")
  const running = data.steps.some((step) => step.state === "running")

  return (
    <DraftProvider>
      <div className="flex min-h-0 flex-1 flex-col">
        <ScrollArea stickToEnd busy={running} controller={scroll} className="flex-1">
          <Timeline project={project} {...data} />
        </ScrollArea>

        {waiting.length > 0 && <WaitingBar requests={waiting} />}

        <Composer
          project={project}
          running={running}
          placeholder="Describe the work"
          onSend={() => scroll.scrollToEnd()}
        >
          <CoordinatorModel project={project} />
        </Composer>
      </div>
    </DraftProvider>
  )
}

function WaitingBar({ requests }: { requests: Request[] }) {
  function show() {
    document.getElementById(`request-${requests[0].id}`)?.scrollIntoView({ block: "center", behavior: "smooth" })
  }

  return (
    <div className="mx-auto w-full max-w-3xl px-4 pb-2">
      <button
        type="button"
        onClick={show}
        className="flex w-full cursor-default items-center gap-2 rounded-md border border-accent bg-surface px-2.5 py-1 text-left outline-ink hover:bg-hover focus-visible:outline-2"
      >
        <span aria-hidden="true" className="size-2 rounded-full bg-accent" />
        <span className="flex-1">
          {requests.length === 1
            ? "1 request waits for your answer"
            : `${requests.length} requests wait for your answer`}
        </span>
        <Kbd keys="j" />
      </button>
    </div>
  )
}

function CoordinatorModel({ project }: { project: string }) {
  const { data } = useSuspenseQuery(projectOf(project))
  const save = api.useMutation("put", "/api/projects/{project}/models")

  return (
    <ModelSelect
      compact
      aria-label="Model of the coordinator"
      value={data.coordinator}
      onChange={(coordinator) =>
        coordinator && save.mutate({ params: { path: { project } }, body: { coordinator, threads: data.threads } })
      }
    />
  )
}
