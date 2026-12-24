import {
  TriggerMenu,
  TriggerMenuContent,
  type TriggerMenuDataItem,
  TriggerMenuEmpty,
  TriggerMenuInput,
  TriggerMenuItem,
  TriggerMenuList,
} from "@ui-sdk/react/trigger-menu"
import type { ComponentProps } from "react"
import { Textarea } from "./textarea"

export type Suggestion = { value: string; label: string; keywords: string[] }

type Props = ComponentProps<typeof Textarea> & {
  search: (query: string, options: { signal: AbortSignal }) => Promise<Suggestion[]>
  onMention: (value: string) => void
}

export function MentionInput({ search, onMention, ...props }: Props) {
  return (
    <TriggerMenu<string> triggers={[{ char: "@", items: search, spaces: 3 }]} onSelect={(value) => onMention(value)}>
      <TriggerMenuInput render={<Textarea {...props} />} />
      <TriggerMenuContent
        side="top"
        align="start"
        sideOffset={6}
        className="max-h-64 min-w-56 overflow-auto rounded-lg border border-line bg-surface p-1 text-ink shadow-lg outline-none"
      >
        <TriggerMenuEmpty className="px-2 py-1 text-muted">Nothing found</TriggerMenuEmpty>
        <TriggerMenuList>
          {(state) =>
            (state.items as TriggerMenuDataItem<string>[]).map((item) => (
              <TriggerMenuItem
                key={item.value}
                value={item.value}
                label={item.label}
                className="flex h-7 cursor-default items-center justify-between gap-4 rounded px-2 outline-none data-highlighted:bg-hover pointer-coarse:h-10"
              >
                <span className="truncate">{item.label}</span>
                <span className="text-muted text-xs">{item.keywords?.[0]}</span>
              </TriggerMenuItem>
            ))
          }
        </TriggerMenuList>
      </TriggerMenuContent>
    </TriggerMenu>
  )
}
