import { useSuspenseQuery } from "@tanstack/react-query"
import { Badge } from "@zehin/ui/badge"
import { Button } from "@zehin/ui/button"
import { api, type Task, tasks } from "../api"
import { formatTime } from "../time"

const groups = [
  { title: "On a schedule", triggers: ["schedule", "check"] },
  { title: "On an event", triggers: ["event"] },
]

export function TaskList({ project }: { project: string }) {
  const { data } = useSuspenseQuery(tasks(project))

  if (data.length === 0) {
    return <p className="p-4 text-muted">No tasks yet. Ask the coordinator in Chat for recurring work.</p>
  }

  return (
    <div className="flex flex-col gap-4 p-3">
      {groups.map((group) => {
        const listed = data.filter((task) => group.triggers.includes(task.trigger))

        return (
          listed.length > 0 && (
            <section key={group.title} className="flex flex-col gap-1.5">
              <h3 className="px-1 text-muted text-xs">{group.title}</h3>
              <ul className="flex flex-col gap-1">
                {listed.map((task) => (
                  <TaskRow key={task.id} project={project} task={task} />
                ))}
              </ul>
            </section>
          )
        )
      })}
    </div>
  )
}

function TaskRow({ project, task }: { project: string; task: Task }) {
  const pause = api.useMutation("post", "/api/projects/{project}/tasks/{task}/pause")
  const resume = api.useMutation("post", "/api/projects/{project}/tasks/{task}/resume")
  const path = { params: { path: { project, task: task.id } } }

  return (
    <li className="flex items-center gap-2 rounded-md border border-line bg-surface px-2.5 py-1.5">
      <div className="min-w-0 flex-1">
        <p className="flex items-center gap-2">
          <span className="truncate font-medium">{task.name}</span>
          {task.paused && <Badge>Paused</Badge>}
        </p>
        <p className="truncate text-muted text-xs">
          {task.occurs}
          {!task.paused && task.nextAt && ` · Next: ${formatTime(task.nextAt)}`}
        </p>
      </div>

      {task.paused ? (
        <Button size="sm" onClick={() => resume.mutate(path)}>
          Resume
        </Button>
      ) : (
        <Button size="sm" onClick={() => pause.mutate(path)}>
          Pause
        </Button>
      )}
    </li>
  )
}
