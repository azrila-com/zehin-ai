import {
  FieldDescription as DescriptionPart,
  FieldError as ErrorPart,
  FieldLabel as LabelPart,
  Field as Part,
} from "@ui-sdk/react/field"
import { cn, type Styled } from "./cn"

export function Field({ className, ...props }: Styled<typeof Part>) {
  return <Part className={cn("flex flex-col gap-1.5", className)} {...props} />
}

export function FieldLabel({ className, ...props }: Styled<typeof LabelPart>) {
  return <LabelPart className={cn("font-medium", className)} {...props} />
}

export function FieldDescription({ className, ...props }: Styled<typeof DescriptionPart>) {
  return <DescriptionPart className={cn("text-muted", className)} {...props} />
}

export function FieldError({ className, ...props }: Styled<typeof ErrorPart>) {
  return <ErrorPart className={cn("text-danger", className)} {...props} />
}
