const date = new Intl.DateTimeFormat("en", { dateStyle: "medium" })
const time = new Intl.DateTimeFormat("en", { dateStyle: "medium", timeStyle: "short" })
const relative = new Intl.RelativeTimeFormat("en", { numeric: "auto" })

const units = [
  ["day", 86400],
  ["hour", 3600],
  ["minute", 60],
] as const

export function formatDate(value: string) {
  return date.format(new Date(value))
}

export function formatTime(value: string) {
  return time.format(new Date(value))
}

export function formatAgo(value: string) {
  const seconds = (Date.now() - Date.parse(value)) / 1000
  const unit = units.find(([, size]) => seconds >= size)

  if (!unit) return "now"

  return relative.format(-Math.floor(seconds / unit[1]), unit[0])
}

export function capitalize(text: string) {
  return text === "xhigh" ? "Extra high" : text.charAt(0).toUpperCase() + text.slice(1)
}
