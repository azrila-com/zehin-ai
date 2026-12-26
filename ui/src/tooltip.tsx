import { formatShortcut } from "@ui-sdk/react/shortcuts"
import { Tooltip as Part, TooltipContent, TooltipTrigger } from "@ui-sdk/react/tooltip"
import type { ComponentProps, ReactElement } from "react"
import { Kbd } from "./shortcuts"

type Props = Pick<ComponentProps<typeof TooltipContent>, "side"> & {
  text: string
  shortcut?: string
  children: ReactElement
}

export function Tooltip({ text, shortcut, side, children }: Props) {
  const hint = shortcut?.startsWith("mod+") ? formatShortcut(shortcut) : undefined

  return (
    <Part delay={300} shortcut={shortcut}>
      <TooltipTrigger render={children} data-hint={hint} />
      <TooltipContent
        side={side}
        sideOffset={6}
        className="flex items-center gap-2 rounded-md bg-ink px-2 py-1 text-canvas text-xs shadow-lg transition-opacity duration-100 data-ending-style:opacity-0 data-starting-style:opacity-0"
      >
        {text}
        {shortcut && <Kbd keys={shortcut} />}
      </TooltipContent>
    </Part>
  )
}
