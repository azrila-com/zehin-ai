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
import { Row } from "@zehin/ui/row"
import { type FormEvent, useState } from "react"
import { api, type Look, messageOf, type Project, projectOf } from "../../../../../api"
import { IconPicker } from "../../../../../components/project-icon"
import { Heading } from "../../../../../components/settings-layout"

export const Route = createFileRoute("/_app/projects/$project/settings/")({
  component: ProjectSection,
})

function ProjectSection() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(projectOf(project))
  const [look, setLook] = useState<Look>({ icon: data.icon, color: data.color })
  const path = { params: { path: { project } } }

  const rename = api.useMutation("put", "/api/projects/{project}/name")
  const saveIcon = api.useMutation("put", "/api/projects/{project}/icon")
  const archive = api.useMutation("post", "/api/projects/{project}/archive")
  const restore = api.useMutation("post", "/api/projects/{project}/restore")

  function saveName(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name")).trim()
    if (name) rename.mutate({ ...path, body: { name } })
  }

  function pick(next: Look) {
    setLook(next)
    saveIcon.mutate({ ...path, body: next })
  }

  const problem = rename.error ?? saveIcon.error

  return (
    <>
      <Heading title="Project">The name and the icon follow the project on every client.</Heading>

      <form onSubmit={saveName} className="flex items-end gap-2">
        <IconPicker value={look} onChange={pick} />

        <Field name="name" className="flex-1">
          <FieldLabel>Project name</FieldLabel>
          <Input key={data.name} required maxLength={80} defaultValue={data.name} autoComplete="off" />
        </Field>
        <Button type="submit" disabled={rename.isPending} focusableWhenDisabled>
          Rename
        </Button>
      </form>
      {problem && <p className="text-danger">{messageOf(problem)}</p>}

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
    <Row className="border-line border-t pt-4" title={<h3>{title}</h3>} description={text}>
      {children}
    </Row>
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
