import { useSuspenseQuery } from "@tanstack/react-query"
import { createScrollAreaController, ScrollArea } from "@zehin/ui/scroll-area"
import { useState } from "react"
import { api, chat, projectOf } from "../api"
import { Composer } from "./composer"
import { DraftProvider } from "./draft"
import { ModelSelect } from "./model-select"
import { RequestQueue } from "./request-card"
import { Timeline } from "./timeline"

export function Chat({ project }: { project: string }) {
  const { data } = useSuspenseQuery(chat(project))
  const [scroll] = useState(createScrollAreaController)
  const waiting = data.requests.filter((request) => request.state === "open" || request.state === "chosen")
  const running = data.steps.some((step) => step.state === "running")

  return (
    <DraftProvider>
      <div className="flex min-h-0 flex-1 flex-col">
        <ScrollArea stickToEnd busy={running} controller={scroll} className="flex-1">
          <Timeline project={project} {...data} />
        </ScrollArea>

        <Composer
          project={project}
          saved={data.draft}
          running={running}
          placeholder="Describe the work"
          onSend={() => scroll.scrollToEnd()}
          dock={waiting.length > 0 && <RequestQueue requests={waiting} threads={data.threads} />}
        >
          <CoordinatorModel project={project} />
        </Composer>
      </div>
    </DraftProvider>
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
