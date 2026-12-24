import type { ComponentProps } from "react"
import { cn } from "./cn"

export function Card({ className, ...props }: ComponentProps<"div">) {
  return (
    <div className={cn("flex flex-col gap-3 rounded-lg border border-line bg-surface p-4", className)} {...props} />
  )
}
