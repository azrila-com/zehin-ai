import type { ComponentProps } from "react"
import { cn } from "./cn"

export function Badge({ className, ...props }: ComponentProps<"span">) {
  return (
    <span
      className={cn("inline-flex h-5 items-center rounded-full border border-line px-2 text-xs text-muted", className)}
      {...props}
    />
  )
}
