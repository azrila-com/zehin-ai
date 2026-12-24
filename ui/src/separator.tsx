import { Separator as Part } from "@ui-sdk/react/separator"
import { cn, type Styled } from "./cn"

export function Separator({ className, ...props }: Styled<typeof Part>) {
  return (
    <Part
      className={cn("shrink-0 bg-line data-[orientation=horizontal]:h-px data-[orientation=vertical]:w-px", className)}
      {...props}
    />
  )
}
