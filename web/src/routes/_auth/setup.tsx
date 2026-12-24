import { createFileRoute, Link, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldError, FieldLabel } from "@zehin/ui/field"
import { PasswordInput } from "@zehin/ui/password-input"
import type { FormEvent } from "react"
import { api } from "../../api"

export const Route = createFileRoute("/_auth/setup")({
  validateSearch: (search: Record<string, unknown>) => ({ token: String(search.token ?? "") }),
  component: Setup,
})

function Setup() {
  const { token } = Route.useSearch()
  const navigate = useNavigate()
  const setUp = api.useMutation("post", "/api/setup", {
    onSuccess: () => navigate({ to: "/" }),
  })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const password = String(new FormData(event.currentTarget).get("password"))
    setUp.mutate({ body: { token, password, timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div>
        <h1 className="text-lg font-semibold">Set the owner password</h1>
        <p className="text-muted">You sign in to {location.host} with this password on each device.</p>
      </div>

      <Field name="password" invalid={setUp.error ? true : undefined}>
        <FieldLabel>Password</FieldLabel>
        <PasswordInput
          required
          minLength={15}
          maxLength={128}
          autoComplete="new-password"
          onValueChange={() => setUp.reset()}
        />
        <FieldDescription>Use 15 characters or more. Keep it in a password manager.</FieldDescription>
        <FieldError match="valueMissing">Enter a password.</FieldError>
        <FieldError match="tooShort">This password is shorter than 15 characters.</FieldError>
        {setUp.error && <FieldError match>{setUp.error.detail}</FieldError>}
      </Field>

      <Button type="submit" variant="primary" disabled={setUp.isPending} focusableWhenDisabled>
        Set password
      </Button>

      {setUp.error?.status === 403 && (
        <Link to="/sign-in" className="text-muted underline underline-offset-2 hover:text-ink">
          Go to sign in
        </Link>
      )}
    </form>
  )
}
