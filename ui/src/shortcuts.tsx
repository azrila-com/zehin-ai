import { formatShortcut } from "@ui-sdk/react/shortcuts"
import { cn } from "./cn"

export { useShortcut } from "@ui-sdk/react/shortcuts"

export function Kbd({ keys, className }: { keys: string; className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={cn("shrink-0 whitespace-nowrap text-xs opacity-60 pointer-coarse:hidden", className)}
    >
      {keys.split(" ").map((key) =>
        key === "then" ? (
          " then "
        ) : (
          <kbd
            key={key}
            className="mx-px inline-block min-w-5 rounded border border-current px-1 text-center font-[system-ui]"
          >
            {key === "+" ? key : formatShortcut(key)}
          </kbd>
        ),
      )}
    </span>
  )
}
