import { useSuspenseQuery } from "@tanstack/react-query"
import { ScrollArea } from "@zehin/ui/scroll-area"
import { Kbd } from "@zehin/ui/shortcuts"
import { api, chat, projectOf, type Request } from "../api"
import { CombinationSelect } from "./combination-select"
import { Composer } from "./composer"
import { DraftProvider } from "./draft"
import { Timeline } from "./timeline"

export function Chat({ project }: { project: string }) {
  const { data } = useSuspenseQuery(chat(project))
  const waiting = data.requests.filter((request) => request.state === "open")

  return (
    <DraftProvider>
      <div className="flex min-h-0 flex-1 flex-col">
        <ScrollArea stickToEnd className="flex-1">
          <Timeline project={project} {...data} />
        </ScrollArea>

        {waiting.length > 0 && <WaitingBar requests={waiting} />}

        <Composer
          project={project}
          running={data.steps.some((step) => step.state === "running")}
          placeholder="Describe the work"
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
    <CombinationSelect
      aria-label="Combination of the coordinator"
      className="h-7 w-auto max-w-64 border-transparent bg-transparent text-muted text-xs hover:bg-hover pointer-coarse:h-9"
      value={data.coordinator}
      onChange={(coordinator) =>
        save.mutate({ params: { path: { project } }, body: { coordinator, threads: data.threads } })
      }
    />
  )
}
