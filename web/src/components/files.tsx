import { IconFileText } from "@tabler/icons-react"
import { ImageViewerTrigger, type Picture } from "@zehin/ui/image-viewer"
import type { ReactNode } from "react"
import type { File } from "../api"

const card = "flex h-14 max-w-48 items-center gap-1.5 rounded-md border border-line px-2.5"

export function Files({ project, files }: { project: string; files: File[] }) {
  const address = (file: File) => `/api/projects/${project}/files/${file.id}/content`
  const images = files.filter((file) => file.mediaType.startsWith("image/"))
  const pictures = images.map((file) => ({ name: file.name, address: address(file) }))

  return (
    <ul className="flex flex-wrap gap-1.5">
      {files.map((file) => (
        <li key={file.id}>
          {images.includes(file) ? (
            <Thumbnail pictures={pictures} index={images.indexOf(file)} />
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
  )
}

export function Thumbnail({ pictures, index }: { pictures: Picture[]; index: number }) {
  const picture = pictures[index]

  return (
    <ImageViewerTrigger
      pictures={pictures}
      index={index}
      aria-label={`Open ${picture.name}`}
      className="block size-14 cursor-default overflow-hidden rounded-md border border-line outline-ink hover:opacity-85 focus-visible:outline-2"
    >
      <img src={picture.address} alt="" className="size-full object-cover" />
    </ImageViewerTrigger>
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
