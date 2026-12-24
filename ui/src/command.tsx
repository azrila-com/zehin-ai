import {
  CommandGroup,
  CommandEmpty as EmptyPart,
  CommandGroupLabel as GroupLabelPart,
  CommandInput as InputPart,
  CommandItem as ItemPart,
  CommandList as ListPart,
  Command as Part,
} from "@ui-sdk/react/command"
import { cn, type Styled } from "./cn"
import { box } from "./input"

export { CommandGroup }

export function Command({ className, ...props }: Styled<typeof Part>) {
  return <Part className={cn("flex min-h-0 flex-col gap-3", className)} {...props} />
}

export function CommandInput({ className, ...props }: Styled<typeof InputPart>) {
  return (
    <InputPart className={cn(box, "px-2.5 placeholder:text-muted focus-visible:outline-2", className)} {...props} />
  )
}

export function CommandList({ className, ...props }: Styled<typeof ListPart>) {
  return <ListPart className={cn("-mx-1 max-h-80 overflow-y-auto", className)} {...props} />
}

export function CommandEmpty({ className, ...props }: Styled<typeof EmptyPart>) {
  return <EmptyPart className={cn("text-muted", className)} {...props} />
}

export function CommandGroupLabel({ className, ...props }: Styled<typeof GroupLabelPart>) {
  return <GroupLabelPart className={cn("px-2 pt-2 pb-1 text-muted text-xs", className)} {...props} />
}

export function CommandItem({ className, ...props }: Styled<typeof ItemPart>) {
  return (
    <ItemPart
      className={cn(
        "flex h-8 cursor-default items-center gap-2 rounded px-2 outline-none data-highlighted:bg-hover pointer-coarse:h-10",
        className,
      )}
      {...props}
    />
  )
}
