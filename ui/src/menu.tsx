import {
  MenuContent as ContentPart,
  MenuItem as ItemPart,
  Menu,
  MenuTrigger,
  MenuSeparator as SeparatorPart,
} from "@ui-sdk/react/menu"
import { cn, type Styled } from "./cn"

export { Menu, MenuTrigger }

export function MenuContent({ className, ...props }: Styled<typeof ContentPart>) {
  return (
    <ContentPart
      sideOffset={4}
      className={cn(
        "min-w-44 rounded-lg border border-line bg-surface p-1 text-ink shadow-lg outline-none",
        "origin-(--transform-origin) transition-[opacity,scale] duration-100 motion-reduce:transition-none",
        "data-starting-style:scale-95 data-starting-style:opacity-0 data-ending-style:scale-95 data-ending-style:opacity-0",
        className,
      )}
      {...props}
    />
  )
}

export function MenuItem({ className, ...props }: Styled<typeof ItemPart>) {
  return (
    <ItemPart
      className={cn(
        "flex h-7 cursor-default items-center gap-2 rounded px-2 outline-none select-none pointer-coarse:h-10",
        "data-destructive:text-danger data-disabled:opacity-50 data-highlighted:bg-hover",
        className,
      )}
      {...props}
    />
  )
}

export function MenuSeparator({ className, ...props }: Styled<typeof SeparatorPart>) {
  return <SeparatorPart className={cn("-mx-1 my-1 h-px bg-line", className)} {...props} />
}
