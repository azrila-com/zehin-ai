import { IconChevronLeft, IconChevronRight, IconFileText, IconX } from "@tabler/icons-react"
import { Button } from "@zehin/ui/button"
import { Dialog, DialogClose, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { type KeyboardEvent, type ReactNode, useState } from "react"
import type { File } from "../api"

export type Picture = { name: string; address: string }

const card = "flex h-14 max-w-48 items-center gap-1.5 rounded-md border border-line px-2.5"

export function Files({ project, files }: { project: string; files: File[] }) {
  const [viewing, setViewing] = useState<number | null>(null)

  const address = (file: File) => `/api/projects/${project}/files/${file.id}/content`
  const images = files.filter((file) => file.mediaType.startsWith("image/"))

  return (
    <>
      <ul className="flex flex-wrap gap-1.5">
        {files.map((file) => (
          <li key={file.id}>
            {images.includes(file) ? (
              <Thumbnail
                picture={{ name: file.name, address: address(file) }}
                onOpen={() => setViewing(images.indexOf(file))}
              />
            ) : (
              <a
                href={address(file)}
                target="_blank"
                rel="noreferrer"
                className={`${card} cursor-default hover:bg-hover`}
              >
                <Named name={file.name} />
              </a>
            )}
          </li>
        ))}
      </ul>

      <Viewer
        pictures={images.map((file) => ({ name: file.name, address: address(file) }))}
        index={viewing}
        onIndexChange={setViewing}
      />
    </>
  )
}

export function Thumbnail({ picture, onOpen }: { picture: Picture; onOpen: () => void }) {
  return (
    <button
      type="button"
      aria-label={`Open ${picture.name}`}
      onClick={onOpen}
      className="block size-14 cursor-default overflow-hidden rounded-md border border-line outline-ink hover:opacity-85 focus-visible:outline-2"
    >
      <img src={picture.address} alt="" className="size-full object-cover" />
    </button>
  )
}

export function FileCard({ name }: { name: string }) {
  return (
    <p className={card}>
      <Named name={name} />
    </p>
  )
}

function Named({ name }: { name: string }): ReactNode {
  return (
    <>
      <IconFileText aria-hidden="true" className="size-4 shrink-0 text-muted" />
      <span className="truncate">{name}</span>
    </>
  )
}

type ViewerProps = {
  pictures: Picture[]
  index: number | null
  onIndexChange: (index: number | null) => void
}

export function Viewer({ pictures, index, onIndexChange }: ViewerProps) {
  const picture = index === null ? null : pictures[index]

  function step(by: number) {
    if (index !== null) onIndexChange((index + by + pictures.length) % pictures.length)
  }

  function turn(event: KeyboardEvent) {
    if (event.key === "ArrowLeft") step(-1)
    if (event.key === "ArrowRight") step(1)
  }

  return (
    <Dialog open={Boolean(picture)} onOpenChange={(open) => !open && onIndexChange(null)}>
      <DialogContent width="4xl" className="gap-3" onKeyDown={turn}>
        <div className="flex items-center gap-1">
          <DialogTitle className="min-w-0 flex-1 truncate">{picture?.name}</DialogTitle>

          {pictures.length > 1 && index !== null && (
            <>
              <Button variant="ghost" size="icon" aria-label="Previous image" onClick={() => step(-1)}>
                <IconChevronLeft aria-hidden="true" />
              </Button>
              <span className="text-muted tabular-nums">
                {index + 1} / {pictures.length}
              </span>
              <Button variant="ghost" size="icon" aria-label="Next image" onClick={() => step(1)}>
                <IconChevronRight aria-hidden="true" />
              </Button>
            </>
          )}

          <DialogClose render={<Button variant="ghost" size="icon" aria-label="Close" />}>
            <IconX aria-hidden="true" />
          </DialogClose>
        </div>

        {picture && (
          <img src={picture.address} alt={picture.name} className="max-h-[75dvh] w-full rounded-md object-contain" />
        )}
      </DialogContent>
    </Dialog>
  )
}
