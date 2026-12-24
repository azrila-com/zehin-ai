import {
  ScrollArea as Part,
  ScrollAreaContent,
  ScrollAreaScrollbar,
  ScrollAreaThumb,
  ScrollAreaViewport,
} from "@ui-sdk/react/scroll-area"
import { cn, type Styled } from "./cn"

export function ScrollArea({ className, children, ...props }: Styled<typeof Part>) {
  return (
    <Part className={cn("relative min-h-0", className)} {...props}>
      <ScrollAreaViewport className="size-full outline-none">
        <ScrollAreaContent>{children}</ScrollAreaContent>
      </ScrollAreaViewport>
      <ScrollAreaScrollbar
        orientation="vertical"
        className="flex w-2 justify-center p-0.5 opacity-0 transition-opacity data-visible:opacity-100"
      >
        <ScrollAreaThumb className="w-full rounded-full bg-edge" />
      </ScrollAreaScrollbar>
    </Part>
  )
}
