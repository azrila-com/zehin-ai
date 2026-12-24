import { Input as Part } from "@ui-sdk/react/input"
import { cn, type Styled } from "./cn"

export const box =
  "h-8 w-full rounded-md border border-edge bg-surface text-ink outline-ink data-disabled:opacity-50 pointer-coarse:h-10 pointer-coarse:text-base"

export function Input({ className, ...props }: Styled<typeof Part>) {
  return (
    <Part
      className={cn(
        box,
        "px-2.5 placeholder:text-muted focus-visible:outline-2 data-invalid:border-danger data-invalid:outline-danger",
        className,
      )}
      {...props}
    />
  )
}
