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

export const statusDot: Record<Status, string> = {
  "waiting-on-you": "bg-accent",
  working: "animate-pulse bg-ink",
  "waiting-on-others": "border border-edge",
  idle: "bg-edge",
  resolved: "bg-line",
}
