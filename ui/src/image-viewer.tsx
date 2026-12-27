import {
  IconChevronLeft,
  IconChevronRight,
  IconDownload,
  IconExternalLink,
  IconX,
  IconZoomIn,
  IconZoomOut,
  IconZoomReset,
} from "@tabler/icons-react"
import {
  DialogContent as ContentPart,
  createDialogController,
  Dialog,
  DialogClose,
  DialogTrigger,
} from "@ui-sdk/react/dialog"
import { createParts, type PartProps, type PrimitiveHandle, usePart, usePrimitive } from "@ui-sdk/react/primitive"
import { type ComponentProps, type KeyboardEvent, useState } from "react"
import { Button } from "./button"
import { DialogTitle } from "./dialog"
import { imageZoom } from "./image-zoom"
import { Tooltip } from "./tooltip"

export type Picture = { name: string; address: string }

type Viewing = { pictures: Picture[]; index: number }

const viewer = createDialogController<Viewing>()

const parts = createParts(imageZoom, { bar: "header", frame: "div", world: "div", image: "img" })

export function ImageViewer() {
  const [opening, setOpening] = useState(0)

  return (
    <Dialog controller={viewer} onOpenChange={(open) => open && setOpening(opening + 1)}>
      <ContentPart<Viewing>
        initialFocus="[data-slot=image-viewer]"
        className="fixed inset-0 size-full bg-canvas text-ink outline-none transition-opacity duration-150 data-ending-style:opacity-0 data-starting-style:opacity-0 motion-reduce:transition-none"
      >
        {({ payload }) => payload && <Stage key={opening} {...payload} />}
      </ContentPart>
    </Dialog>
  )
}

type TriggerProps = Omit<ComponentProps<typeof DialogTrigger>, "controller" | "payload"> & {
  pictures: Picture[]
  index?: number
}

export function ImageViewerTrigger({ pictures, index = 0, ...props }: TriggerProps) {
  return <DialogTrigger controller={viewer} payload={{ pictures, index }} {...props} />
}

function Stage({ pictures, index: first }: Viewing) {
  const [index, setIndex] = useState(first)
  const handle = usePrimitive(imageZoom, {
    onOutsidePress: (event) => viewer.close({ reason: "outside-press", event }),
  })
  const { api } = handle
  const picture = pictures[index] ?? { name: "", address: "" }
  const several = pictures.length > 1

  function turn(by: number) {
    setIndex((index + by + pictures.length) % pictures.length)
  }

  function turnWithKeys(event: KeyboardEvent) {
    if (!several || !api.fitted() || event.ctrlKey || event.metaKey || event.altKey) return
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return

    event.preventDefault()
    turn(event.key === "ArrowLeft" ? -1 : 1)
  }

  return (
    <Root handle={handle} className="flex size-full flex-col outline-none" onKeyDown={turnWithKeys}>
      <parts.Bar className="flex flex-wrap items-center justify-end gap-x-1 border-line border-b bg-surface py-1.5 pr-1.5 pl-3">
        {({ percent, idle, fitted, largest }) => (
          <>
            <DialogTitle className="min-w-40 flex-1 truncate">{picture.name || "Image"}</DialogTitle>

            <div className="flex items-center gap-1 pointer-coarse:gap-0">
              {several && (
                <>
                  <Tooltip text="Previous image" shortcut={fitted ? "arrowleft" : undefined}>
                    <Button variant="ghost" size="icon" aria-label="Previous image" onClick={() => turn(-1)}>
                      <IconChevronLeft aria-hidden="true" />
                    </Button>
                  </Tooltip>
                  <span className="shrink-0 text-muted tabular-nums">
                    {index + 1} / {pictures.length}
                  </span>
                  <Tooltip text="Next image" shortcut={fitted ? "arrowright" : undefined}>
                    <Button variant="ghost" size="icon" aria-label="Next image" onClick={() => turn(1)}>
                      <IconChevronRight aria-hidden="true" />
                    </Button>
                  </Tooltip>
                </>
              )}

              <Tooltip text="Zoom out" shortcut="-">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Zoom out"
                  disabled={idle || fitted}
                  focusableWhenDisabled
                  onClick={api.zoomOut}
                >
                  <IconZoomOut aria-hidden="true" />
                </Button>
              </Tooltip>
              <span className="w-10 text-center text-muted tabular-nums max-sm:hidden">{!idle && `${percent}%`}</span>
              <Tooltip text="Zoom in" shortcut="+">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Zoom in"
                  disabled={idle || largest}
                  focusableWhenDisabled
                  onClick={api.zoomIn}
                >
                  <IconZoomIn aria-hidden="true" />
                </Button>
              </Tooltip>
              <Tooltip text="Fit to the view" shortcut="0">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="Fit to the view"
                  disabled={idle || fitted}
                  focusableWhenDisabled
                  onClick={api.fit}
                >
                  <IconZoomReset aria-hidden="true" />
                </Button>
              </Tooltip>

              {downloads(picture.address) ? (
                <Tooltip text="Download">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Download the image"
                    render={<a href={picture.address} download={picture.name} />}
                  >
                    <IconDownload aria-hidden="true" />
                  </Button>
                </Tooltip>
              ) : (
                <Tooltip text="Open in a new tab">
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label="Open the image in a new tab"
                    render={<a href={picture.address} target="_blank" rel="noreferrer" />}
                  >
                    <IconExternalLink aria-hidden="true" />
                  </Button>
                </Tooltip>
              )}

              <DialogClose render={<Button variant="ghost" size="icon" aria-label="Close" />}>
                <IconX aria-hidden="true" />
              </DialogClose>
            </div>
          </>
        )}
      </parts.Bar>

      <parts.Frame className="relative min-h-0 flex-1 touch-none overflow-clip data-movable:cursor-grab data-movable:data-panning:cursor-grabbing">
        {({ status }) => (
          <>
            <parts.World className="absolute top-0 left-0 opacity-0 data-ready:opacity-100 motion-safe:data-smooth:transition-transform">
              <parts.Image
                key={picture.address}
                src={picture.address}
                alt={picture.name}
                className="block max-w-none select-none bg-surface shadow-float"
              />
            </parts.World>

            {status !== "ready" && (
              <p aria-live="polite" className="absolute inset-0 grid place-items-center text-muted">
                {status === "loading" ? "Loading…" : "The image could not be loaded."}
              </p>
            )}
          </>
        )}
      </parts.Frame>
    </Root>
  )
}

function Root({ handle, ...props }: PartProps<"div"> & { handle: PrimitiveHandle<typeof imageZoom> }) {
  return usePart(handle, "root", {}, props, "div")
}

function downloads(address: string) {
  const { origin, protocol } = new URL(address, location.href)

  return origin === location.origin || protocol === "blob:" || protocol === "data:"
}
