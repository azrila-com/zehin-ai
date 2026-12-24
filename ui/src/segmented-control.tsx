import {
  SegmentedControl as Part,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from "@ui-sdk/react/segmented-control"
import { cn } from "./cn"

type Props<Value extends string> = {
  items: { value: Value; label: string }[]
  value: Value
  onValueChange: (value: Value) => void
  "aria-label": string
  className?: string
}

export function SegmentedControl<Value extends string>({
  items,
  value,
  onValueChange,
  className,
  ...props
}: Props<Value>) {
  return (
    <Part
      value={value}
      onValueChange={(next) => next && onValueChange(next as Value)}
      className={cn("relative flex rounded-lg bg-hover p-0.5", className)}
      {...props}
    >
      <SegmentedControlIndicator className="absolute top-(--segmented-control-indicator-top) left-(--segmented-control-indicator-left) h-(--segmented-control-indicator-height) w-(--segmented-control-indicator-width) rounded-md bg-surface shadow-sm transition-[left,width] duration-150 motion-reduce:transition-none" />
      {items.map((item) => (
        <SegmentedControlItem
          key={item.value}
          value={item.value}
          className="relative flex h-7 flex-1 cursor-default items-center justify-center rounded-md px-3 text-muted outline-ink focus-visible:outline-2 data-checked:text-ink pointer-coarse:h-9"
        >
          {item.label}
        </SegmentedControlItem>
      ))}
    </Part>
  )
}
