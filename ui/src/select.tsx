import type { ChangeDetails } from "@ui-sdk/core"
import {
  Select as Part,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectTrigger,
  SelectValue,
  type SelectValueChangeReason,
} from "@ui-sdk/react/select"
import { Check, ChevronsUpDown } from "lucide-react"
import { cn } from "./cn"
import { box } from "./input"

type Props = {
  items: { value: string; label: string }[]
  value?: string | null
  defaultValue?: string
  onValueChange?: (value: string | null, details: ChangeDetails<SelectValueChangeReason>) => void
  placeholder?: string
  name?: string
  required?: boolean
  disabled?: boolean
  "aria-label"?: string
  className?: string
}

export function Select({ "aria-label": label, className, ...props }: Props) {
  return (
    <Part<string, false> multiple={false} {...props}>
      <SelectTrigger
        aria-label={label}
        className={cn(
          box,
          "flex cursor-default items-center justify-between gap-2 px-2.5 text-left focus-visible:outline-2 data-placeholder:text-muted",
          className,
        )}
      >
        <SelectValue className="truncate" />
        <ChevronsUpDown aria-hidden="true" className="size-3.5 shrink-0 text-muted" />
      </SelectTrigger>
      <SelectContent
        sideOffset={4}
        className="max-h-(--available-height) min-w-(--anchor-width) overflow-auto rounded-lg border border-line bg-surface p-1 text-ink shadow-lg outline-none"
      >
        {props.items.map((item) => (
          <SelectItem
            key={item.value}
            value={item.value}
            className="flex h-7 cursor-default items-center justify-between gap-3 rounded px-2 outline-none select-none data-highlighted:bg-hover pointer-coarse:h-10"
          >
            {item.label}
            <SelectItemIndicator>
              <Check aria-hidden="true" className="size-3.5" />
            </SelectItemIndicator>
          </SelectItem>
        ))}
      </SelectContent>
    </Part>
  )
}
