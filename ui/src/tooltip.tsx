import { Tooltip as Part, TooltipContent, TooltipTrigger } from "@ui-sdk/react/tooltip"
import type { ComponentProps, ReactElement } from "react"

type Props = Pick<ComponentProps<typeof TooltipContent>, "side"> & {
  text: string
  children: ReactElement
}

export function Tooltip({ text, side, children }: Props) {
  return (
    <Part delay={300}>
      <TooltipTrigger render={children} />
      <TooltipContent
        side={side}
        sideOffset={6}
        className="rounded-md bg-ink px-2 py-1 text-canvas text-xs shadow-lg transition-opacity duration-100 data-ending-style:opacity-0 data-starting-style:opacity-0"
      >
        {text}
      </TooltipContent>
    </Part>
  )
}
