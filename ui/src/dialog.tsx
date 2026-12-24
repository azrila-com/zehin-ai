import {
  DialogContent as ContentPart,
  DialogDescription as DescriptionPart,
  Dialog,
  DialogBackdrop,
  DialogClose,
  DialogTrigger,
  DialogTitle as TitlePart,
} from "@ui-sdk/react/dialog"
import { cn, type Styled } from "./cn"

export { Dialog, DialogClose, DialogTrigger }

export const backdrop =
  "fixed inset-0 bg-overlay transition-opacity duration-150 data-ending-style:opacity-0 data-starting-style:opacity-0"

export const panel =
  "fixed inset-0 m-auto flex h-fit max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] flex-col gap-4 overflow-auto rounded-xl border border-line bg-surface p-5 text-ink shadow-xl outline-none transition-[opacity,scale] duration-150 data-ending-style:scale-95 data-ending-style:opacity-0 data-starting-style:scale-95 data-starting-style:opacity-0 motion-reduce:transition-none"

export function DialogContent({ className, ...props }: Styled<typeof ContentPart>) {
  return (
    <>
      <DialogBackdrop className={backdrop} />
      <ContentPart className={cn(panel, "max-w-md", className)} {...props} />
    </>
  )
}

export function DialogTitle({ className, ...props }: Styled<typeof TitlePart>) {
  return <TitlePart className={cn("font-semibold text-base", className)} {...props} />
}

export function DialogDescription({ className, ...props }: Styled<typeof DescriptionPart>) {
  return <DescriptionPart className={cn("text-muted", className)} {...props} />
}
