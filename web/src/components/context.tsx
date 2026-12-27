import { IconDots, IconFileText, IconFolder, IconPencil, IconPlus, IconTrash } from "@tabler/icons-react"
import { useSuspenseQuery } from "@tanstack/react-query"
import { Button } from "@zehin/ui/button"
import { Menu, MenuContent, MenuItem, MenuTrigger } from "@zehin/ui/menu"
import { Textarea } from "@zehin/ui/textarea"
import { Tooltip } from "@zehin/ui/tooltip"
import { type ReactNode, useRef, useState } from "react"
import { api, type Entry, knowledge, messageOf, type File as Saved } from "../api"
import { upload } from "../upload"
import { Viewer } from "./files"
import { NameDialog } from "./name-dialog"

type Save = (body: string) => void

export function ContextTab({ project }: { project: string }) {
  const { data } = useSuspenseQuery(knowledge(project))
  const path = { project }

  const setGoal = api.useMutation("put", "/api/projects/{project}/goal")
  const editInstruction = api.useMutation("put", "/api/projects/{project}/instructions/{entry}")
  const editMemory = api.useMutation("put", "/api/projects/{project}/memory/{entry}")
  const deleteMemory = api.useMutation("delete", "/api/projects/{project}/memory/{entry}")

  return (
    <div className="flex flex-col gap-5 p-3">
      <Section title="Project goal">
        <Editable
          text={data.goal}
          empty="No goal yet. The coordinator saves it from your first answer."
          label="Project goal"
          onSave={(body) => setGoal.mutate({ params: { path }, body: { body } })}
        />
      </Section>

      <Section title="Project instructions">
        <Entries
          entries={data.instructions}
          empty="No instructions yet. The coordinator saves a standing rule that you state in Chat."
          label="Project instruction"
          onSave={(entry, body) => editInstruction.mutate({ params: { path: { ...path, entry } }, body: { body } })}
        />
      </Section>

      <Section title="Project memory">
        <Entries
          entries={data.memory}
          empty="No memory yet. The coordinator saves useful facts and decisions here."
          label="Memory entry"
          onSave={(entry, body) => editMemory.mutate({ params: { path: { ...path, entry } }, body: { body } })}
          onDelete={(entry) => deleteMemory.mutate({ params: { path: { ...path, entry } } })}
        />
      </Section>

      <FilesSection project={project} files={data.files} />
    </div>
  )
}

function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-1.5">
      <header className="flex h-7 items-center justify-between px-1">
        <h3 className="text-muted text-xs">{title}</h3>
        {action}
      </header>
      {children}
    </section>
  )
}

type EntriesProps = {
  entries: Entry[]
  empty: string
  label: string
  onSave: (entry: string, body: string) => void
  onDelete?: (entry: string) => void
}

function Entries({ entries, empty, label, onSave, onDelete }: EntriesProps) {
  if (entries.length === 0) return <p className="px-1 text-muted">{empty}</p>

  return (
    <ul className="flex flex-col gap-1">
      {entries.map((entry) => (
        <li key={entry.id}>
          <Editable
            text={entry.body}
            empty=""
            label={label}
            onSave={(body) => onSave(entry.id, body)}
            onDelete={onDelete && (() => onDelete(entry.id))}
          />
        </li>
      ))}
    </ul>
  )
}

type EditableProps = { text: string; empty: string; label: string; onSave: Save; onDelete?: () => void }

function Editable({ text, empty, label, onSave, onDelete }: EditableProps) {
  const [draft, setDraft] = useState<string | null>(null)

  function save() {
    if (draft === null) return

    onSave(draft.trim())
    setDraft(null)
  }

  if (draft !== null) {
    return (
      <div className="flex flex-col gap-1.5">
        <Textarea
          autoFocus
          autoResize
          aria-label={label}
          value={draft}
          onValueChange={(value) => setDraft(value)}
          submitShortcut="mod+enter"
          onSubmit={save}
          onKeyDown={(event) => {
            if (event.key !== "Escape") return

            event.preventDefault()
            setDraft(null)
          }}
        />
        <div className="flex justify-end gap-1.5">
          <Button size="sm" variant="ghost" onClick={() => setDraft(null)}>
            Cancel
          </Button>
          <Tooltip text="Save" shortcut="mod+enter">
            <Button size="sm" variant="primary" onClick={save}>
              Save
            </Button>
          </Tooltip>
        </div>
      </div>
    )
  }

  return (
    <div className="group/entry flex items-start gap-1 rounded-md px-1 hover:bg-hover">
      <p
        className={`min-w-0 flex-1 select-text whitespace-pre-wrap py-1 [overflow-wrap:anywhere] ${text ? "" : "text-muted"}`}
      >
        {text || empty}
      </p>
      <div className="flex shrink-0 opacity-0 focus-within:opacity-100 group-hover/entry:opacity-100 pointer-coarse:opacity-100">
        <Tooltip text="Edit">
          <Button variant="ghost" size="icon" aria-label={`Edit: ${label}`} onClick={() => setDraft(text)}>
            <IconPencil aria-hidden="true" />
          </Button>
        </Tooltip>
        {onDelete && (
          <Tooltip text="Delete">
            <Button variant="ghost" size="icon" aria-label={`Delete: ${label}`} onClick={onDelete}>
              <IconTrash aria-hidden="true" />
            </Button>
          </Tooltip>
        )}
      </div>
    </div>
  )
}

function FilesSection({ project, files }: { project: string; files: Saved[] }) {
  const filePicker = useRef<HTMLInputElement>(null)
  const folderPicker = useRef<HTMLInputElement>(null)
  const [problem, setProblem] = useState("")
  const [naming, setNaming] = useState(false)
  const createFolder = api.useMutation("post", "/api/projects/{project}/folders", {
    onError: (error) => setProblem(messageOf(error)),
  })

  async function folder(name: string, parent?: string) {
    const created = await createFolder.mutateAsync({ params: { path: { project } }, body: { name, parent } })
    return created.id
  }

  async function uploadAll(chosen: FileList | null) {
    const folders = new Map<string, string>()
    setProblem("")

    for (const file of chosen ?? []) {
      const names = file.webkitRelativePath.split("/").slice(0, -1)
      let parent: string | undefined
      let key = ""

      for (const name of names) {
        key += `/${name}`
        if (!folders.has(key)) folders.set(key, await folder(name, parent))
        parent = folders.get(key)
      }

      const refused = await upload(project, file, { parent })
      if (refused) setProblem(refused)
    }
  }

  return (
    <Section
      title="Files"
      action={
        <Menu>
          <MenuTrigger render={<Button variant="ghost" size="icon" aria-label="Add files" />}>
            <IconPlus aria-hidden="true" />
          </MenuTrigger>
          <MenuContent align="end">
            <MenuItem onSelect={() => filePicker.current?.click()}>Upload files</MenuItem>
            <MenuItem onSelect={() => folderPicker.current?.click()}>Upload folder</MenuItem>
            <MenuItem onSelect={() => setNaming(true)}>New folder</MenuItem>
          </MenuContent>
        </Menu>
      }
    >
      <input ref={filePicker} type="file" multiple hidden onChange={(event) => uploadAll(event.currentTarget.files)} />
      <input
        ref={(element) => {
          folderPicker.current = element
          element?.setAttribute("webkitdirectory", "")
        }}
        type="file"
        multiple
        hidden
        onChange={(event) => uploadAll(event.currentTarget.files)}
      />

      <NameDialog
        title="New folder"
        label="Name"
        open={naming}
        onOpenChange={setNaming}
        onSave={(name) => {
          setProblem("")
          createFolder.mutate({ params: { path: { project } }, body: { name } })
        }}
      />

      {problem && <p className="px-1 text-danger">{problem}</p>}
      {files.length === 0 && (
        <p className="px-1 text-muted">No files yet. A file that you send in Chat appears here.</p>
      )}

      <Tree project={project} files={files} parent={null} />
    </Section>
  )
}

function Tree({ project, files, parent }: { project: string; files: Saved[]; parent: string | null }) {
  const here = files.filter((file) => file.parent === parent)
  if (here.length === 0) return null

  return (
    <ul className={parent ? "ml-3 border-line border-l pl-1" : ""}>
      {here.map((file) => (
        <li key={file.id}>
          <Row project={project} file={file} />
          {file.folder && <Tree project={project} files={files} parent={file.id} />}
        </li>
      ))}
    </ul>
  )
}

function Row({ project, file }: { project: string; file: Saved }) {
  const rename = api.useMutation("put", "/api/projects/{project}/files/{file}/name")
  const remove = api.useMutation("delete", "/api/projects/{project}/files/{file}")
  const [renaming, setRenaming] = useState(false)
  const [viewing, setViewing] = useState<number | null>(null)
  const path = { project, file: file.id }
  const address = `/api/projects/${project}/files/${file.id}/content`
  const image = file.mediaType.startsWith("image/")
  const Icon = file.folder ? IconFolder : IconFileText

  return (
    <>
      <div className="group/file flex h-7 items-center gap-1.5 rounded-md px-1 hover:bg-hover pointer-coarse:h-10">
        <Icon aria-hidden="true" className="size-4 shrink-0 text-muted" />
        {file.folder && <span className="min-w-0 flex-1 truncate">{file.name}</span>}
        {image && (
          <button
            type="button"
            onClick={() => setViewing(0)}
            className="min-w-0 flex-1 cursor-default truncate text-left outline-ink hover:underline focus-visible:outline-2"
          >
            {file.name}
          </button>
        )}
        {!file.folder && !image && (
          <a
            href={address}
            target="_blank"
            rel="noreferrer"
            className="min-w-0 flex-1 cursor-default truncate hover:underline"
          >
            {file.name}
          </a>
        )}

        <Viewer pictures={[{ name: file.name, address }]} index={viewing} onIndexChange={setViewing} />

        <Menu>
          <MenuTrigger
            render={
              <Button
                variant="ghost"
                size="icon"
                aria-label={`Actions for ${file.name}`}
                className="size-6 opacity-0 focus-visible:opacity-100 group-hover/file:opacity-100 data-open:opacity-100 pointer-coarse:opacity-100"
              />
            }
          >
            <IconDots aria-hidden="true" />
          </MenuTrigger>
          <MenuContent align="end">
            <MenuItem onSelect={() => setRenaming(true)}>Rename</MenuItem>
            <MenuItem data-destructive onSelect={() => remove.mutate({ params: { path } })}>
              Delete
            </MenuItem>
          </MenuContent>
        </Menu>

        <NameDialog
          title="Rename"
          label="Name"
          start={file.name}
          open={renaming}
          onOpenChange={setRenaming}
          onSave={(name) => rename.mutate({ params: { path }, body: { name } })}
        />
      </div>

      {rename.error && <p className="px-1 text-danger">{messageOf(rename.error)}</p>}
    </>
  )
}
