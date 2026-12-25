import { Textarea as Part } from "@ui-sdk/react/textarea"
import { cn, type Styled } from "./cn"

const framed =
  "rounded-md border border-edge bg-surface px-2.5 py-1.5 outline-ink focus-visible:outline-2 data-invalid:border-danger"

export function Textarea({ bare, className, ...props }: Styled<typeof Part> & { bare?: boolean }) {
  return (
    <Part
      className={cn(
        "max-h-60 min-h-8 w-full resize-none text-ink placeholder:text-muted data-disabled:opacity-50 pointer-coarse:text-base",
        bare ? "bg-transparent outline-none" : framed,
        className,
      )}
      {...props}
    />
  )
}
