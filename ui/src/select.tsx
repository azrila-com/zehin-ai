import { IconCheck, IconSelector } from "@tabler/icons-react"
import type { ChangeDetails } from "@ui-sdk/core"
import {
  Select as Part,
  SelectContent,
  SelectGroup,
  SelectGroupLabel,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
  type SelectValueChangeReason,
} from "@ui-sdk/react/select"
import { cn } from "./cn"
import { box } from "./input"

const inline =
  "h-7 rounded-md border border-transparent text-muted text-xs outline-ink hover:bg-hover data-disabled:opacity-50 pointer-coarse:h-9"

type Item = { value: string; label: string }

type Props = {
  items: Item[]
  groups?: { label: string; items: Item[] }[]
  value?: string | null
  defaultValue?: string
  onValueChange?: (value: string | null, details: ChangeDetails<SelectValueChangeReason>) => void
  placeholder?: string
  name?: string
  required?: boolean
  disabled?: boolean
  compact?: boolean
  "aria-label"?: string
  className?: string
}

export function Select({ "aria-label": label, className, compact, items, groups = [], ...props }: Props) {
  return (
    <Part<string, false> multiple={false} items={[...items, ...groups.flatMap((group) => group.items)]} {...props}>
      <SelectTrigger
        aria-label={label}
        className={cn(
          compact ? inline : box,
          "flex cursor-default items-center justify-between gap-2 px-2.5 text-left focus-visible:outline-2 data-placeholder:text-muted",
          className,
        )}
      >
        <SelectValue className="truncate" />
        <IconSelector aria-hidden="true" className="size-3.5 shrink-0 text-muted" />
      </SelectTrigger>
      <SelectContent
        sideOffset={4}
        className="max-h-(--available-height) min-w-(--anchor-width) overflow-auto rounded-lg border border-line bg-surface p-1 text-ink shadow-lg outline-none"
      >
        {items.map(option)}

        {groups.map((group) => (
          <SelectGroup key={group.label}>
            <SelectGroupLabel className="px-2 pt-2 pb-1 text-muted text-xs">{group.label}</SelectGroupLabel>
            {group.items.map(option)}
          </SelectGroup>
        ))}
      </SelectContent>
    </Part>
  )
}

function option(item: Item) {
  return (
    <SelectItem
      key={item.value}
      value={item.value}
      className="flex h-7 cursor-default items-center justify-between gap-3 rounded px-2 outline-none select-none data-highlighted:bg-hover pointer-coarse:h-10"
    >
      {item.label}
      <SelectItemIndicator>
        <IconCheck aria-hidden="true" className="size-3.5" />
      </SelectItemIndicator>
    </SelectItem>
  )
}
