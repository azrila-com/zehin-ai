import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { Input } from "@zehin/ui/input"
import { PasswordInput } from "@zehin/ui/password-input"
import { Textarea } from "@zehin/ui/textarea"
import type { FormEvent } from "react"
import { api, type Connector, messageOf } from "../api"

export function AccountForm({ connector, onSaved }: { connector: Connector; onSaved: () => void }) {
  const save = api.useMutation("post", "/api/accounts", { onSuccess: onSaved })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const form = new FormData(event.currentTarget)
    const settings = Object.fromEntries(
      connector.fields.map((field) => [field.name, String(form.get(field.name) ?? "")]),
    )

    save.mutate({ body: { connector: connector.name, name: String(form.get("account")), settings } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <Field name="account">
        <FieldLabel>Name</FieldLabel>
        <Input required maxLength={80} autoComplete="off" />
        <FieldDescription>The name that you see when you select this account for a project.</FieldDescription>
      </Field>

      {connector.fields.map((field) => (
        <Field key={field.name} name={field.name}>
          <FieldLabel>{field.label}</FieldLabel>
          {field.lines ? (
            <Textarea rows={3} required={!field.optional} autoComplete="off" spellCheck={false} />
          ) : field.secret ? (
            <PasswordInput required={!field.optional} autoComplete="off" />
          ) : (
            <Input required={!field.optional} autoComplete="off" />
          )}
          <FieldDescription>
            {field.help}
            {field.guide && (
              <>
                {" "}
                <a
                  href={field.guide}
                  target="_blank"
                  rel="noreferrer"
                  className="underline underline-offset-2 hover:text-ink"
                >
                  Open the guide
                </a>
              </>
            )}
          </FieldDescription>
        </Field>
      ))}

      {save.error && <p className="text-danger">{messageOf(save.error)}</p>}

      <Button type="submit" variant="primary" className="self-end" disabled={save.isPending} focusableWhenDisabled>
        {save.isPending ? "Connecting…" : "Connect"}
      </Button>
    </form>
  )
}
