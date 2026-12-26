import { PopoverContent as ContentPart, Popover, PopoverTrigger } from "@ui-sdk/react/popover"
import { cn, type Styled } from "./cn"

export { Popover, PopoverTrigger }

export function PopoverContent({ className, ...props }: Styled<typeof ContentPart>) {
  return (
    <ContentPart
      sideOffset={6}
      className={cn(
        "rounded-xl border border-line bg-surface p-1.5 text-ink shadow-float outline-none",
        "transition-opacity duration-100 data-ending-style:opacity-0 data-starting-style:opacity-0 motion-reduce:transition-none",
        className,
      )}
      {...props}
    />
  )
}
