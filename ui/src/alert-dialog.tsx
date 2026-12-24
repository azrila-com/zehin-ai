import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogTrigger,
  AlertDialogContent as ContentPart,
  createAlertDialogController,
  AlertDialogDescription as DescriptionPart,
  AlertDialogTitle as TitlePart,
} from "@ui-sdk/react/alert-dialog"
import { cn, type Styled } from "./cn"
import { backdrop, panel } from "./dialog"

export { AlertDialog, AlertDialogClose, AlertDialogTrigger, createAlertDialogController }

export function AlertDialogContent({ className, ...props }: Styled<typeof ContentPart>) {
  return (
    <>
      <AlertDialogBackdrop className={backdrop} />
      <ContentPart className={cn(panel, "max-w-sm", className)} {...props} />
    </>
  )
}

export function AlertDialogTitle({ className, ...props }: Styled<typeof TitlePart>) {
  return <TitlePart className={cn("font-semibold text-base", className)} {...props} />
}

export function AlertDialogDescription({ className, ...props }: Styled<typeof DescriptionPart>) {
  return <DescriptionPart className={cn("text-muted", className)} {...props} />
}
