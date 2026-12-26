import { type ButtonProps, Button as Part } from "@ui-sdk/react/button"
import { cn } from "./cn"

const variants = {
  primary: "bg-ink text-canvas hover:bg-ink/85 data-disabled:bg-hover data-disabled:text-muted",
  secondary: "border border-edge bg-surface text-ink hover:bg-hover data-disabled:opacity-50",
  ghost: "text-ink hover:bg-hover data-open:bg-hover data-disabled:opacity-50",
  danger: "border border-edge bg-surface text-danger hover:bg-hover data-disabled:opacity-50",
}

const sizes = {
  md: "h-8 px-3 pointer-coarse:h-10 pointer-coarse:px-4",
  sm: "h-7 px-2 pointer-coarse:h-9 pointer-coarse:px-3",
  icon: "h-7 min-w-7 px-1.5 pointer-coarse:h-9 pointer-coarse:min-w-9 [&_svg]:size-4",
}

type Props = Omit<ButtonProps, "className"> & {
  variant?: keyof typeof variants
  size?: keyof typeof sizes
  className?: string
}

export function Button({ variant = "secondary", size = "md", className, ...props }: Props) {
  return (
    <Part
      className={cn(
        "inline-flex shrink-0 cursor-default items-center justify-center gap-1.5 rounded-md font-medium whitespace-nowrap select-none",
        "outline-offset-2 outline-ink transition-colors focus-visible:outline-2",
        "data-disabled:pointer-events-none data-pending:cursor-progress data-pending:opacity-60",
        variants[variant],
        sizes[size],
        className,
      )}
      {...props}
    />
  )
}
