import { Input as Part } from "@ui-sdk/react/input"
import { cn, type Styled } from "./cn"

export const box =
  "h-8 w-full rounded-md border border-edge bg-surface text-ink outline-ink data-disabled:opacity-50 pointer-coarse:h-10 pointer-coarse:text-base"

const framed = `${box} px-2.5 focus-visible:outline-2 data-invalid:border-danger data-invalid:outline-danger`

const plain =
  "h-7 w-full bg-transparent text-ink outline-none data-disabled:opacity-50 pointer-coarse:h-9 pointer-coarse:text-base"

export function Input({ bare, className, ...props }: Styled<typeof Part> & { bare?: boolean }) {
  return <Part className={cn("placeholder:text-muted", bare ? plain : framed, className)} {...props} />
}
