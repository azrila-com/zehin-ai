import { Collapsible, CollapsiblePanel, CollapsibleTrigger as TriggerPart } from "@ui-sdk/react/collapsible"
import { cn, type Styled } from "./cn"

export { Collapsible, CollapsiblePanel }

export function CollapsibleTrigger({ className, ...props }: Styled<typeof TriggerPart>) {
  return (
    <TriggerPart
      className={cn("cursor-default rounded outline-ink hover:text-ink focus-visible:outline-2", className)}
      {...props}
    />
  )
}
