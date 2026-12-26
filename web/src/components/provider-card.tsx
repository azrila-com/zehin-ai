import { IconDots, IconX } from "@tabler/icons-react"
import { useQueryClient } from "@tanstack/react-query"
import {
  AlertDialog,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  createAlertDialogController,
} from "@zehin/ui/alert-dialog"
import { Button } from "@zehin/ui/button"
import { Card } from "@zehin/ui/card"
import {
  createDialogController,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from "@zehin/ui/dialog"
import { Field, FieldLabel } from "@zehin/ui/field"
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from "@zehin/ui/menu"
import { PasswordInput } from "@zehin/ui/password-input"
import { Row } from "@zehin/ui/row"
import { SegmentedControl } from "@zehin/ui/segmented-control"
import { type FormEvent, type ReactNode, useState } from "react"
import { api, type Provider, providers } from "../api"
import { formatTime } from "../time"
import { Terminal } from "./terminal"

type Method = Exclude<Provider["signIn"], "none">

const methods: { value: Method; label: string }[] = [
  { value: "subscription", label: "Subscription" },
  { value: "key", label: "API key" },
]

const prompts: Record<string, string> = {
  claude: "Follow the prompts. The CLI prints a token at the end. Paste the token below.",
  codex:
    "Open the printed link and enter the code in your browser. Close this panel when the CLI says that you are signed in.",
}

const secrets = {
  token: { path: "/api/providers/{name}/token", label: "Token", action: "Save token", help: "" },
  key: {
    path: "/api/providers/{name}/key",
    label: "API key",
    action: "Save key",
    help: "The server saves the key. It does not show the key again.",
  },
} as const

export function ProviderCard({ provider }: { provider: Provider }) {
  const update = api.useMutation("post", "/api/providers/{name}/install")
  const path = { params: { path: { name: provider.name } } }

  return (
    <Card>
      <Row title={<h3>{provider.label}</h3>} description={<State provider={provider} />}>
        {provider.signedIn ? (
          <Manage provider={provider} onUpdate={() => update.mutate(path)} />
        ) : (
          <SignIn provider={provider} />
        )}
      </Row>

      {update.isPending && <p className="text-muted">Updating {provider.label}…</p>}
      {update.error && <p className="text-danger">{update.error.detail}</p>}
      {update.data?.version === provider.version && (
        <p className="text-muted">Version {provider.version} is the newest version.</p>
      )}

      {provider.limitedUntil && (
        <p className="text-accent">
          The usage limit is reached. Work continues at {formatTime(provider.limitedUntil)}.
        </p>
      )}

      {provider.usage.length > 0 && (
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 text-muted">
          {provider.usage.map((window) => (
            <div key={window.name} className="contents">
              <dt>{window.name}</dt>
              <dd>
                {Math.round(window.used)}% used
                {window.resetsAt && ` · resets ${formatTime(window.resetsAt)}`}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </Card>
  )
}

function State({ provider }: { provider: Provider }) {
  const dot = provider.limitedUntil ? "bg-accent" : provider.signedIn ? "bg-ink" : "border border-edge"
  const method = provider.signIn === "key" ? "an API key" : "a subscription"

  return (
    <span className="flex items-start gap-2">
      <span aria-hidden="true" className={`mt-1.5 size-2 shrink-0 rounded-full ${dot}`} />
      {provider.signedIn ? `Signed in with ${method} · Version ${provider.version}` : "Not signed in"}
    </span>
  )
}

function SignIn({ provider }: { provider: Provider }) {
  const install = api.useMutation("post", "/api/providers/{name}/install")
  const path = { params: { path: { name: provider.name } } }

  function opened(open: boolean) {
    if (open) install.mutate(path)
  }

  return (
    <Dialog onOpenChange={opened}>
      <DialogTrigger render={<Button />}>Sign in</DialogTrigger>
      <DialogContent width="2xl" className="mt-[6vh]">
        <Title>Sign in to {provider.label}</Title>

        {install.isPending && <p className="text-muted">Getting the newest version of {provider.label}…</p>}
        {install.isSuccess && <Methods provider={provider} />}

        {install.error && (
          <Notice action="Try again" onAction={() => install.mutate(path)}>
            <p className="text-danger">{install.error.detail}</p>
          </Notice>
        )}
      </DialogContent>
    </Dialog>
  )
}

function Manage({ provider, onUpdate }: { provider: Provider; onUpdate: () => void }) {
  const [signIn] = useState(() => createDialogController())
  const [signOut] = useState(() => createAlertDialogController())
  const end = api.useMutation("delete", "/api/providers/{name}/sign-in")

  return (
    <>
      <Menu>
        <MenuTrigger render={<Button variant="ghost" size="icon" aria-label={`${provider.label} actions`} />}>
          <IconDots aria-hidden="true" />
        </MenuTrigger>
        <MenuContent align="end">
          <MenuItem onSelect={() => signIn.setOpen(true)}>Sign in again</MenuItem>
          <MenuItem onSelect={onUpdate}>Update</MenuItem>
          <MenuSeparator />
          <MenuItem destructive onSelect={() => signOut.setOpen(true)}>
            Sign out
          </MenuItem>
        </MenuContent>
      </Menu>

      <Dialog controller={signIn}>
        <DialogContent width="2xl" className="mt-[6vh]">
          <Title>Sign in to {provider.label} again</Title>
          <Methods provider={provider} onSaved={() => signIn.setOpen(false)} />
        </DialogContent>
      </Dialog>

      <AlertDialog controller={signOut}>
        <AlertDialogContent>
          <AlertDialogTitle>Sign out of {provider.label}</AlertDialogTitle>
          <AlertDialogDescription>
            Work that needs {provider.label} waits until you sign in again.
          </AlertDialogDescription>

          {end.error && <p className="text-danger">{end.error.detail}</p>}

          <div className="flex justify-end gap-2">
            <AlertDialogClose render={<Button />}>Cancel</AlertDialogClose>
            <AlertDialogClose
              render={<Button variant="danger" />}
              action={() => end.mutateAsync({ params: { path: { name: provider.name } } })}
            >
              Sign out
            </AlertDialogClose>
          </div>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

function Title({ children }: { children: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <DialogTitle>{children}</DialogTitle>
      <DialogClose render={<Button variant="ghost" size="icon" aria-label="Close" />}>
        <IconX aria-hidden="true" />
      </DialogClose>
    </div>
  )
}

function Methods({ provider, onSaved }: { provider: Provider; onSaved?: () => void }) {
  const [method, setMethod] = useState<Method>(provider.signIn === "key" ? "key" : "subscription")

  return (
    <>
      {provider.signIn === "none" && (
        <SegmentedControl
          aria-label="Sign-in method"
          className="self-start"
          items={methods}
          value={method}
          onValueChange={setMethod}
        />
      )}

      {method === "subscription" && <Subscription provider={provider} onSaved={onSaved} />}
      {method === "key" && <Secret kind="key" provider={provider} onSaved={onSaved} />}
    </>
  )
}

function Subscription({ provider, onSaved }: { provider: Provider; onSaved?: () => void }) {
  const queryClient = useQueryClient()
  const [attempt, setAttempt] = useState(0)
  const [ended, setEnded] = useState("")

  async function end(reason: string) {
    await queryClient.invalidateQueries({ queryKey: providers.queryKey })

    setEnded(reason || "The CLI stopped.")
  }

  function restart() {
    setEnded("")
    setAttempt(attempt + 1)
  }

  return (
    <>
      <DialogDescription>{prompts[provider.name]}</DialogDescription>
      <Terminal key={attempt} provider={provider.name} onEnd={end} />

      {ended && (
        <Notice action="Start again" onAction={restart}>
          <p className="text-muted">{ended}</p>
        </Notice>
      )}

      {provider.name === "claude" && <Secret kind="token" provider={provider} onSaved={onSaved} />}
    </>
  )
}

function Secret({ kind, provider, onSaved }: { kind: keyof typeof secrets; provider: Provider; onSaved?: () => void }) {
  const secret = secrets[kind]
  const save = api.useMutation("put", secret.path, { onSuccess: onSaved })

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const value = String(new FormData(event.currentTarget).get("secret"))
    save.mutate({ params: { path: { name: provider.name } }, body: { value } })
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-2">
      <div className="flex items-end gap-2">
        <Field name="secret" className="flex-1">
          <FieldLabel>{secret.label}</FieldLabel>
          <PasswordInput required autoComplete="off" />
        </Field>
        <Button type="submit" variant="primary" disabled={save.isPending} focusableWhenDisabled>
          {secret.action}
        </Button>
      </div>

      {secret.help && <p className="text-muted">{secret.help}</p>}
      {save.error && <p className="text-danger">{save.error.detail}</p>}
    </form>
  )
}

function Notice({ action, onAction, children }: { action: string; onAction: () => void; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3">
      <div className="min-w-0 flex-1">{children}</div>
      <Button size="sm" onClick={onAction}>
        {action}
      </Button>
    </div>
  )
}
