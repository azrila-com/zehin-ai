import { Radio, RadioGroup } from "@ui-sdk/react/radio"
import type { ReactNode } from "react"
import { cn } from "./cn"

type Props<Value extends string> = {
  items: Value[]
  value: Value
  onValueChange: (value: Value) => void
  children: (item: Value) => ReactNode
  "aria-label": string
  className?: string
}

export function RadioTiles<Value extends string>({
  items,
  value,
  onValueChange,
  children,
  className,
  ...props
}: Props<Value>) {
  return (
    <RadioGroup
      value={value}
      onValueChange={(next) => next && onValueChange(next)}
      className={cn("grid gap-0.5", className)}
      {...props}
    >
      {items.map((item) => (
        <Radio
          key={item}
          value={item}
          aria-label={item}
          className="grid size-7 cursor-default place-items-center rounded-md border border-transparent outline-ink hover:bg-hover focus-visible:outline-2 data-checked:border-edge pointer-coarse:size-8"
        >
          {children(item)}
        </Radio>
      ))}
    </RadioGroup>
  )
}
