import { Switch as Part, SwitchThumb } from "@ui-sdk/react/switch"
import { cn, type Styled } from "./cn"

export function Switch({ className, ...props }: Omit<Styled<typeof Part>, "children">) {
  return (
    <Part
      className={cn(
        "flex h-5 w-9 shrink-0 cursor-default items-center rounded-full bg-edge p-0.5 outline-ink outline-offset-2 transition-colors focus-visible:outline-2 data-checked:bg-ink data-disabled:opacity-50",
        className,
      )}
      {...props}
    >
      <SwitchThumb className="size-4 rounded-full bg-surface transition-transform data-checked:translate-x-4" />
    </Part>
  )
}
