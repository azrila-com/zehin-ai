import { TabsList as ListPart, TabsPanel as PanelPart, Tabs as Part, TabsTab as TabPart } from "@ui-sdk/react/tabs"
import { cn, type Styled } from "./cn"

export function Tabs({ className, ...props }: Styled<typeof Part>) {
  return <Part className={cn("flex min-h-0 flex-col", className)} {...props} />
}

export function TabsList({ className, ...props }: Styled<typeof ListPart>) {
  return <ListPart className={cn("flex shrink-0 gap-1 border-line border-b px-2", className)} {...props} />
}

export function TabsTab({ className, ...props }: Styled<typeof TabPart>) {
  return (
    <TabPart
      className={cn(
        "-mb-px flex h-9 cursor-default items-center gap-1.5 border-transparent border-b-2 px-2 text-muted outline-ink outline-offset-[-2px] hover:text-ink focus-visible:outline-2 data-selected:border-ink data-selected:text-ink",
        className,
      )}
      {...props}
    />
  )
}

export function TabsPanel({ className, ...props }: Styled<typeof PanelPart>) {
  return <PanelPart className={cn("min-h-0 flex-1 overflow-auto outline-none", className)} {...props} />
}
