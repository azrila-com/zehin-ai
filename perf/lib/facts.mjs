import { openApi } from "./session.mjs"

// Reads from the test server what the measurement clicks on: the projects and threads
// of the seed, with their sizes and with the last message of each conversation.
export async function discover(target) {
  const api = await openApi(target)
  const { data: all } = await api.get("/api/projects")
  const names = new Map(all.map((project) => [project.id, project.name]))
  const projects = []

  for (const project of all) {
    const chat = await api.get(`/api/projects/${project.id}/chat`)

    projects.push({
      id: project.id,
      name: project.name,
      archived: project.archived,
      messages: chat.data.messages.length,
      steps: chat.data.steps.length,
      bytes: chat.bytes,
      last: chat.data.messages.at(-1)?.id,
      threads: chat.data.threads,
    })
  }

  const first = projects.find((project) => !project.archived)
  const threads = []

  for (const thread of first.threads) {
    const view = await api.get(`/api/projects/${first.id}/threads/${thread.id}`)

    names.set(thread.id, `{${thread.name}}`)
    threads.push({
      id: thread.id,
      name: thread.name,
      status: thread.status,
      environment: view.data.thread.environment,
      messages: view.data.messages.length,
      steps: view.data.steps.length,
      bytes: view.bytes,
      last: view.data.messages.at(-1)?.id,
    })
  }

  const { data: tasks } = await api.get(`/api/projects/${first.id}/tasks`)
  const small = {}

  for (const part of ["", "/threads", "/tasks", "/context", "/connections", "/access", "/environment"]) {
    small[part || "/"] = (await api.get(`/api/projects/${first.id}${part}`)).bytes
  }

  await api.close()

  threads.sort((a, b) => b.messages - a.messages)

  const others = projects
    .filter((project) => project !== first && !project.archived)
    .sort((a, b) => b.messages - a.messages)

  return {
    names,
    first,
    others,
    projects,
    threads,
    task: tasks[0]?.name,
    summary: {
      projects: projects.map(({ name, messages, steps, bytes, threads: list }) => ({
        name,
        messages,
        steps,
        bytes,
        threads: list.length,
      })),
      threads: threads.map(({ name, status, environment, messages, steps, bytes }) => ({
        name,
        status,
        environment,
        messages,
        steps,
        bytes,
      })),
      small,
    },
  }
}
