import type { ReactNode } from "react"
import { cn } from "./cn"

type Props = {
  title: ReactNode
  description?: ReactNode
  children?: ReactNode
  className?: string
}

export function Row({ title, description, children, className }: Props) {
  return (
    <div className={cn("flex items-center gap-3", className)}>
      <div className="min-w-0 flex-1">
        <div className="truncate font-medium">{title}</div>
        {description && <div className="text-muted">{description}</div>}
      </div>

      {children}
    </div>
  )
}
