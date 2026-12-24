import { createFileRoute, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Field, FieldError, FieldLabel } from "@zehin/ui/field"
import { PasswordInput } from "@zehin/ui/password-input"
import type { FormEvent } from "react"
import { api } from "../../api"

export const Route = createFileRoute("/_auth/sign-in")({
  component: SignIn,
})

function SignIn() {
  const navigate = useNavigate()
  const signIn = api.useMutation("post", "/api/session", {
    onSuccess: () => navigate({ to: "/" }),
  })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const password = String(new FormData(event.currentTarget).get("password"))
    signIn.mutate({ body: { password } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <div>
        <h1 className="text-lg font-semibold">Sign in</h1>
        <p className="text-muted">{location.host}</p>
      </div>

      <Field name="password" invalid={signIn.error ? true : undefined}>
        <FieldLabel>Password</FieldLabel>
        <PasswordInput required onValueChange={() => signIn.reset()} />
        <FieldError match="valueMissing">Enter the owner password.</FieldError>
        {signIn.error && <FieldError match>{signIn.error.detail}</FieldError>}
      </Field>

      <Button type="submit" variant="primary" disabled={signIn.isPending} focusableWhenDisabled>
        Sign in
      </Button>
    </form>
  )
}
