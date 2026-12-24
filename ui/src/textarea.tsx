import { Textarea as Part } from "@ui-sdk/react/textarea"
import { cn, type Styled } from "./cn"

export function Textarea({ className, ...props }: Styled<typeof Part>) {
  return (
    <Part
      className={cn(
        "max-h-60 min-h-8 w-full resize-none rounded-md border border-edge bg-surface px-2.5 py-1.5 text-ink outline-ink placeholder:text-muted focus-visible:outline-2 data-disabled:opacity-50 data-invalid:border-danger pointer-coarse:text-base",
        className,
      )}
      {...props}
    />
  )
}
