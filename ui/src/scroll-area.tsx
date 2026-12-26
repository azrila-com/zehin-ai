import { IconArrowDown, IconDots } from "@tabler/icons-react"
import {
  createScrollAreaController,
  ScrollArea as Part,
  ScrollAreaContent,
  ScrollAreaScrollbar,
  ScrollAreaScrollToEnd,
  ScrollAreaThumb,
  ScrollAreaViewport,
} from "@ui-sdk/react/scroll-area"
import { cn, type Styled } from "./cn"

export { createScrollAreaController }

export function ScrollArea({ className, children, busy, ...props }: Styled<typeof Part> & { busy?: boolean }) {
  return (
    <Part className={cn("relative min-h-0", className)} {...props}>
      <ScrollAreaViewport className="size-full outline-none">
        <ScrollAreaContent>{children}</ScrollAreaContent>
      </ScrollAreaViewport>

      {props.stickToEnd && (
        <ScrollAreaScrollToEnd
          aria-label="Go to the end"
          className="absolute bottom-2 left-1/2 grid size-8 -translate-x-1/2 cursor-default place-items-center rounded-full border border-line bg-surface text-ink opacity-0 shadow-md outline-ink transition-opacity hover:bg-hover focus-visible:outline-2 data-visible:opacity-100 motion-reduce:transition-none pointer-coarse:size-10 [&_svg]:size-4"
        >
          {busy ? <IconDots aria-hidden="true" className="animate-pulse" /> : <IconArrowDown aria-hidden="true" />}
        </ScrollAreaScrollToEnd>
      )}

      <ScrollAreaScrollbar
        orientation="vertical"
        className="flex w-2 justify-center p-0.5 opacity-0 transition-opacity data-visible:opacity-100"
      >
        <ScrollAreaThumb className="w-full rounded-full bg-edge" />
      </ScrollAreaScrollbar>
    </Part>
  )
}
