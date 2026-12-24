import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, useNavigate } from "@tanstack/react-router"
import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@zehin/ui/alert-dialog"
import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { Input } from "@zehin/ui/input"
import type { FormEvent } from "react"
import { api, messageOf, type Project, projectOf } from "../../../../../api"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/")({
  component: ProjectSection,
})

function ProjectSection() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const path = { params: { path: { project } } }

  const rename = api.useMutation("put", "/api/projects/{project}/name")
  const archive = api.useMutation("post", "/api/projects/{project}/archive")
  const restore = api.useMutation("post", "/api/projects/{project}/restore")

  function saveName(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name")).trim()
    if (name) rename.mutate({ ...path, body: { name } })
  }

  return (
    <>
      <Heading title="Project">The name follows the project on every client.</Heading>

      <form onSubmit={saveName} className="flex items-end gap-2">
        <Field name="name" className="flex-1">
          <FieldLabel>Project name</FieldLabel>
          <Input key={data.name} required maxLength={80} defaultValue={data.name} autoComplete="off" />
        </Field>
        <Button type="submit" disabled={rename.isPending} focusableWhenDisabled>
          Rename
        </Button>
      </form>
      {rename.error && <p className="text-danger">{messageOf(rename.error)}</p>}

      {data.archived ? (
        <Action
          title="Restore"
          text="The project returns to the active list. The coordinator checks the requests that were open. Every task stays paused."
        >
          <Button onClick={() => restore.mutate(path)}>Restore</Button>
        </Action>
      ) : (
        <Action
          title="Archive"
          text="The running step finishes. No further step starts and all tasks pause. The requests leave Inbox."
        >
          <Button onClick={() => archive.mutate(path)}>Archive</Button>
        </Action>
      )}

      <Action
        title="Delete permanently"
        text="The project cannot be opened or restored after that. Its tasks, requests, files and thread environments are removed."
      >
        <DeleteProject project={data} />
      </Action>
    </>
  )
}

function Action({ title, text, children }: { title: string; text: string; children: React.ReactNode }) {
  return (
    <section className="flex items-center gap-4 border-line border-t pt-4">
      <div className="min-w-0 flex-1">
        <h3 className="font-medium">{title}</h3>
        <p className="text-muted">{text}</p>
      </div>
      {children}
    </section>
  )
}

function DeleteProject({ project }: { project: Project }) {
  const navigate = useNavigate()
  const remove = api.useMutation("delete", "/api/projects/{project}", { onSuccess: () => navigate({ to: "/" }) })

  function confirm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name"))
    remove.mutate({ params: { path: { project: project.id } }, body: { name } })
  }

  return (
    <AlertDialog>
      <AlertDialogTrigger render={<Button variant="danger" />}>Delete</AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogTitle>Delete {project.name} permanently</AlertDialogTitle>
        <AlertDialogDescription>
          This removes the conversation, the threads, the tasks, the requests, the files and the thread environments of
          this project. You cannot undo it.
        </AlertDialogDescription>

        <form onSubmit={confirm} className="flex flex-col gap-4">
          <Field name="name">
            <FieldLabel>Project name</FieldLabel>
            <Input required autoComplete="off" />
            <FieldDescription>Enter “{project.name}” to confirm.</FieldDescription>
          </Field>

          {remove.error && <p className="text-danger">{messageOf(remove.error)}</p>}

          <div className="flex justify-end gap-2">
            <AlertDialogClose render={<Button />}>Cancel</AlertDialogClose>
            <Button type="submit" variant="danger" disabled={remove.isPending} focusableWhenDisabled>
              Delete permanently
            </Button>
          </div>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  )
}
