import { IconEye, IconEyeOff } from "@tabler/icons-react"
import { PasswordInput as Part, PasswordInputControl, PasswordInputToggle } from "@ui-sdk/react/password-input"
import type { ComponentProps } from "react"
import { cn, type Styled } from "./cn"
import { box } from "./input"

type Props = Omit<Styled<typeof Part>, "children"> &
  Pick<ComponentProps<"input">, "placeholder" | "minLength" | "maxLength">

export function PasswordInput({ className, placeholder, minLength, maxLength, ...props }: Props) {
  return (
    <Part
      className={cn(
        box,
        "flex items-center has-[input:focus-visible]:outline-2 has-[input[data-invalid]]:border-danger has-[input[data-invalid]]:outline-danger",
        className,
      )}
      {...props}
    >
      <PasswordInputControl
        placeholder={placeholder}
        minLength={minLength}
        maxLength={maxLength}
        className="h-full min-w-0 flex-1 bg-transparent px-2.5 outline-none placeholder:text-muted"
      />
      <PasswordInputToggle
        aria-label="Show password"
        className="mr-1 grid size-6 shrink-0 place-items-center rounded text-muted outline-ink hover:text-ink focus-visible:outline-2 pointer-coarse:size-8 [&_svg]:size-4"
      >
        {(state) => (state.visible ? <IconEyeOff aria-hidden="true" /> : <IconEye aria-hidden="true" />)}
      </PasswordInputToggle>
    </Part>
  )
}
