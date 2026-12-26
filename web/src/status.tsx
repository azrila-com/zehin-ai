import { IconCircleCheck } from "@tabler/icons-react"
import type { Thread } from "./api"

type Status = Thread["status"]

export const statuses: Status[] = ["waiting-on-you", "working", "waiting-on-others", "idle", "resolved"]

export const statusLabel: Record<Status, string> = {
  "waiting-on-you": "Waiting on you",
  working: "Working",
  "waiting-on-others": "Waiting on others",
  idle: "Idle",
  resolved: "Resolved",
}

const dot: Partial<Record<Status, string>> = {
  "waiting-on-you": "bg-accent",
  working: "animate-pulse bg-ink",
  "waiting-on-others": "border border-edge",
}

export function StatusMark({ status }: { status: Status }) {
  if (status === "resolved") return <IconCircleCheck aria-hidden="true" className="size-3.5 shrink-0" />
  if (!dot[status]) return null

  return <span aria-hidden="true" className={`size-1.5 shrink-0 rounded-full ${dot[status]}`} />
}
