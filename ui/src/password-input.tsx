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
        className="mr-1 grid size-6 shrink-0 place-items-center rounded text-muted outline-ink hover:text-ink focus-visible:outline-2 pointer-coarse:size-8"
      >
        {(state) => <Eye crossed={state.visible} />}
      </PasswordInputToggle>
    </Part>
  )
}

function Eye({ crossed }: { crossed: boolean }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className="size-4"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z" />
      <circle cx="12" cy="12" r="3" />
      {crossed && <path d="m4 4 16 16" />}
    </svg>
  )
}
