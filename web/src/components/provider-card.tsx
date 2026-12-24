import { useQueryClient } from "@tanstack/react-query"
import { Badge } from "@zehin/ui/badge"
import { Button } from "@zehin/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from "@zehin/ui/dialog"
import { Field, FieldLabel } from "@zehin/ui/field"
import { PasswordInput } from "@zehin/ui/password-input"
import { type FormEvent, useState } from "react"
import { api, type Provider, providers } from "../api"
import { formatTime } from "../time"
import { Terminal } from "./terminal"

const prompts: Record<string, string> = {
  claude: "Follow the prompts. The CLI prints a token at the end. Paste the token below.",
  codex:
    "Open the printed link and enter the code in your browser. Close this panel when the CLI says that you are signed in.",
}

export function ProviderCard({ provider }: { provider: Provider }) {
  const install = api.useMutation("post", "/api/providers/{name}/install")
  const signOut = api.useMutation("delete", "/api/providers/{name}/sign-in")
  const path = { params: { path: { name: provider.name } } }

  return (
    <section className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4">
      <header className="flex flex-wrap items-center gap-2">
        <h3 className="font-medium">{provider.label}</h3>
        <Badge>{provider.version ? `Version ${provider.version}` : "Not installed"}</Badge>
        {provider.version && <Badge>{provider.signedIn ? "Signed in" : "Not signed in"}</Badge>}

        <Button size="sm" className="ml-auto" onClick={() => install.mutateAsync(path)}>
          {provider.version ? "Update" : "Install"}
        </Button>
      </header>

      {install.error && <p className="text-danger">{install.error.detail}</p>}
      {install.data && install.data.version === provider.version && (
        <p className="text-muted">Version {provider.version} is the newest version.</p>
      )}

      {provider.version && provider.signIn === "none" && <SignIn provider={provider} />}

      {provider.signIn !== "none" && (
        <div className="flex items-center gap-2">
          <p className="text-muted">
            {provider.signIn === "key" ? "Signed in with an API key." : "Signed in with a subscription."}
          </p>
          <Button size="sm" variant="ghost" className="ml-auto" onClick={() => signOut.mutateAsync(path)}>
            Sign out
          </Button>
        </div>
      )}

      {provider.limitedUntil && (
        <p className="text-accent">
          The usage limit is reached. Work continues at {formatTime(provider.limitedUntil)}.
        </p>
      )}

      {provider.usage.length > 0 && (
        <ul className="flex flex-wrap gap-x-4 text-muted">
          {provider.usage.map((window) => (
            <li key={window.name}>
              {window.name}: {Math.round(window.used)}% used
              {window.resetsAt && ` · resets ${formatTime(window.resetsAt)}`}
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function SignIn({ provider }: { provider: Provider }) {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const setKey = api.useMutation("put", "/api/providers/{name}/key")
  const path = { path: { name: provider.name } }

  function close(next: boolean) {
    setOpen(next)
    if (!next) queryClient.invalidateQueries({ queryKey: providers.queryKey })
  }

  function saveKey(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const value = String(new FormData(event.currentTarget).get("key"))
    setKey.mutate({ params: path, body: { value } })
  }

  return (
    <div className="flex flex-col gap-3">
      <Dialog open={open} onOpenChange={close}>
        <DialogTrigger render={<Button variant="primary" className="self-start" />}>Sign in</DialogTrigger>
        <DialogContent className="max-w-2xl">
          <DialogTitle>Sign in to {provider.label}</DialogTitle>
          <DialogDescription>{prompts[provider.name]}</DialogDescription>
          {open && <Terminal provider={provider.name} />}
          {provider.name === "claude" && <TokenForm provider={provider} onSaved={() => close(false)} />}
        </DialogContent>
      </Dialog>

      <form onSubmit={saveKey} className="flex items-end gap-2">
        <Field name="key" className="flex-1">
          <FieldLabel>Or use an API key</FieldLabel>
          <PasswordInput required autoComplete="off" />
        </Field>
        <Button type="submit" disabled={setKey.isPending} focusableWhenDisabled>
          Save
        </Button>
      </form>

      {setKey.error && <p className="text-danger">{setKey.error.detail}</p>}
    </div>
  )
}

function TokenForm({ provider, onSaved }: { provider: Provider; onSaved: () => void }) {
  const setToken = api.useMutation("put", "/api/providers/{name}/token", { onSuccess: onSaved })

  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const value = String(new FormData(event.currentTarget).get("token"))
    setToken.mutate({ params: { path: { name: provider.name } }, body: { value } })
  }

  return (
    <form onSubmit={save} className="flex items-end gap-2">
      <Field name="token" className="flex-1">
        <FieldLabel>Token</FieldLabel>
        <PasswordInput required autoComplete="off" />
      </Field>
      <Button type="submit" variant="primary" disabled={setToken.isPending} focusableWhenDisabled>
        Save token
      </Button>
    </form>
  )
}
