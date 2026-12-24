import {
  StepperItem as ItemPart,
  StepperList as ListPart,
  Stepper as Part,
  StepperIndicator,
  StepperPanel,
  StepperTitle,
  StepperTrigger,
} from "@ui-sdk/react/stepper"
import { cn, type Styled } from "./cn"

export { StepperPanel }

export function Stepper({ className, ...props }: Styled<typeof Part>) {
  return <Part className={cn("flex flex-col gap-8", className)} {...props} />
}

export function StepperList({ className, ...props }: Styled<typeof ListPart>) {
  return <ListPart className={cn("flex gap-1.5", className)} {...props} />
}

export function StepperStep({ className, children, ...props }: Styled<typeof ItemPart>) {
  return (
    <ItemPart className={cn("min-w-0 flex-1", className)} {...props}>
      <StepperTrigger className="group flex w-full cursor-default flex-col gap-1.5 rounded-sm py-1 text-left outline-ink outline-offset-2 focus-visible:outline-2">
        <StepperIndicator className="h-0.5 w-full rounded-full bg-line data-complete:bg-ink data-current:bg-ink" />
        <StepperTitle
          render={<span />}
          className="truncate text-muted data-current:font-medium data-current:text-ink group-hover:data-complete:text-ink max-sm:hidden"
        >
          {children}
        </StepperTitle>
      </StepperTrigger>
    </ItemPart>
  )
}
