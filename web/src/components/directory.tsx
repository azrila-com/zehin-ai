import { useQuery, useSuspenseQuery } from "@tanstack/react-query"
import { Badge } from "@zehin/ui/badge"
import { Button } from "@zehin/ui/button"
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "@zehin/ui/collapsible"
import { Dialog, DialogContent, DialogDescription, DialogTitle, DialogTrigger } from "@zehin/ui/dialog"
import { PasswordInput } from "@zehin/ui/password-input"
import { type FormEvent, useState } from "react"
import { type Account, accounts, api, type Connector, connectors } from "../api"
import { formatTime } from "../time"
import { AccountForm } from "./account-form"
import { CopyButton } from "./markdown"

export function Directory() {
  const { data: directory } = useSuspenseQuery(connectors)
  const { data: saved } = useSuspenseQuery(accounts)

  return (
    <ul className="flex flex-col gap-3">
      {directory.map((connector) => (
        <li key={connector.name} className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4">
          <header className="flex items-start gap-3">
            <div className="min-w-0 flex-1">
              <h3 className="font-medium">{connector.label}</h3>
              <p className="text-muted">{connector.about}</p>
            </div>
            <Connect connector={connector} />
          </header>

          {saved
            .filter((account) => account.connector === connector.name)
            .map((account) => (
              <AccountRow key={account.id} account={account} connector={connector} />
            ))}
        </li>
      ))}
    </ul>
  )
}

function Connect({ connector }: { connector: Connector }) {
  const [open, setOpen] = useState(false)

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger render={<Button size="sm" />}>
        {connector.separate ? "Add custom MCP" : "Connect an account"}
      </DialogTrigger>
      <DialogContent>
        <DialogTitle>{connector.label}</DialogTitle>
        <DialogDescription>The server checks the connection before it saves the account.</DialogDescription>
        {open && <AccountForm connector={connector} onSaved={() => setOpen(false)} />}
      </DialogContent>
    </Dialog>
  )
}

function AccountRow({ account, connector }: { account: Account; connector: Connector }) {
  const remove = api.useMutation("delete", "/api/accounts/{account}")
  const [open, setOpen] = useState(false)

  return (
    <section className="flex flex-col gap-2 border-line border-t pt-3">
      <div className="flex items-center gap-2">
        <span className="min-w-0 flex-1 truncate font-medium">{account.name}</span>
        <Button size="sm" variant="ghost" onClick={() => remove.mutate({ params: { path: { account: account.id } } })}>
          Remove
        </Button>
      </div>

      {account.webhook && connector.events && (
        <div className="flex flex-col gap-1 text-xs">
          <p className="text-muted">{connector.events.help}</p>
          <Copyable label="Webhook address" value={account.webhook.address} />
          {connector.events.given ? (
            <SecretForm account={account.id} />
          ) : (
            <Copyable label="Secret" value={account.webhook.secret} />
          )}
          <p className="text-muted">
            {account.webhook.delivered
              ? `Last delivery: ${formatTime(account.webhook.delivered)}`
              : "No delivery reached this server yet."}
          </p>
        </div>
      )}

      <Collapsible open={open} onOpenChange={setOpen}>
        <CollapsibleTrigger className="text-muted text-xs underline underline-offset-2">Tools</CollapsibleTrigger>
        <CollapsiblePanel>{open && <Tools account={account.id} />}</CollapsiblePanel>
      </Collapsible>
    </section>
  )
}

function SecretForm({ account }: { account: string }) {
  const save = api.useMutation("put", "/api/accounts/{account}/secret")

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const value = String(new FormData(event.currentTarget).get("secret"))
    save.mutate({ params: { path: { account } }, body: { value } })
  }

  return (
    <form onSubmit={submit} className="flex items-center gap-2">
      <PasswordInput
        name="secret"
        required
        aria-label="Secret from the service"
        placeholder="Secret from the service"
      />
      <Button type="submit" size="sm" disabled={save.isPending} focusableWhenDisabled>
        {save.isSuccess ? "Saved" : "Save"}
      </Button>
    </form>
  )
}

function Copyable({ label, value }: { label: string; value: string }) {
  return (
    <p className="flex items-center gap-2">
      <span className="shrink-0 text-muted">{label}</span>
      <code className="min-w-0 flex-1 truncate">{value}</code>
      <CopyButton label={`Copy the ${label.toLowerCase()}`} read={() => value} />
    </p>
  )
}

function Tools({ account }: { account: string }) {
  const { data, error } = useQuery(
    api.queryOptions("get", "/api/accounts/{account}/tools", { params: { path: { account } } }),
  )

  if (error) return <p className="pt-2 text-danger text-xs">{error.detail}</p>
  if (!data) return <p className="pt-2 text-muted text-xs">Loading…</p>

  return (
    <ul className="flex flex-col gap-1 pt-2">
      {data.map((tool) => (
        <li key={tool.name} className="flex items-center gap-2 text-xs">
          <span className="min-w-0 flex-1 truncate">{tool.title}</span>
          <Badge>{tool.read ? "Read" : "Write"}</Badge>
        </li>
      ))}
    </ul>
  )
}
