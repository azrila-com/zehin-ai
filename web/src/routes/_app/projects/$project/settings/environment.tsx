import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Field, FieldDescription, FieldLabel } from "@zehin/ui/field"
import { Select } from "@zehin/ui/select"
import { Textarea } from "@zehin/ui/textarea"
import { type FormEvent, useState } from "react"
import { api, messageOf } from "../../../../../api"
import { Heading } from "../../../../../components/settings-layout"

const networks = [
  { value: "limited", label: "Limited: package registries and the domains below" },
  { value: "full", label: "Full: any domain" },
  { value: "none", label: "None: no outbound access" },
]

export const Route = createFileRoute("/_app/projects/$project/settings/environment")({
  loader: ({ context, params }) => context.queryClient.query({ ...environmentOf(params.project), staleTime: "static" }),
  component: EnvironmentSection,
})

function environmentOf(project: string) {
  return api.queryOptions("get", "/api/projects/{project}/environment", { params: { path: { project } } })
}

function EnvironmentSection() {
  const { project } = Route.useParams()
  const { data } = useSuspenseQuery(environmentOf(project))
  const [network, setNetwork] = useState(data.network)
  const path = { params: { path: { project } } }

  const save = api.useMutation("put", "/api/projects/{project}/environment")
  const rebuild = api.useMutation("post", "/api/projects/{project}/environment/rebuild")

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const form = new FormData(event.currentTarget)
    const domains = String(form.get("domains")).split(/\s+/).filter(Boolean)

    save.mutate({
      ...path,
      body: { network, domains, variables: String(form.get("variables")), setup: String(form.get("setup")) },
    })
  }

  return (
    <>
      <Heading title="Environment">
        A thread that runs code works in its own container. Every environment of this project starts from this setting.
        A running thread keeps the setting that it started with.
      </Heading>

      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field>
          <FieldLabel>Network access</FieldLabel>
          <Select
            items={networks}
            value={network}
            onValueChange={(value) => value && setNetwork(value as typeof network)}
          />
          <FieldDescription>
            With network access, a thread can send out what it can read. That includes the sign-in of its provider.
          </FieldDescription>
        </Field>

        {network === "limited" && (
          <Field name="domains">
            <FieldLabel>More domains</FieldLabel>
            <Textarea
              rows={3}
              defaultValue={data.domains.join("\n")}
              spellCheck={false}
              placeholder="api.example.com"
            />
            <FieldDescription>One domain on each line. A domain includes its subdomains.</FieldDescription>
          </Field>
        )}

        <Field name="variables">
          <FieldLabel>Environment variables</FieldLabel>
          <Textarea rows={3} defaultValue={data.variables} spellCheck={false} placeholder="DATABASE_URL=postgres://…" />
          <FieldDescription>One NAME=value on each line.</FieldDescription>
        </Field>

        <Field name="setup">
          <FieldLabel>Setup script</FieldLabel>
          <Textarea
            rows={5}
            defaultValue={data.setup}
            spellCheck={false}
            placeholder="npm install --global typescript"
          />
          <FieldDescription>
            Commands that run one time before the first thread. The server saves the result for the next threads.
          </FieldDescription>
        </Field>

        {(save.error || rebuild.error) && <p className="text-danger">{messageOf(save.error ?? rebuild.error)}</p>}

        <div className="flex items-center gap-2">
          <Button type="submit" variant="primary" disabled={save.isPending} focusableWhenDisabled>
            {save.isSuccess && !save.isPending ? "Saved" : "Save"}
          </Button>
          <Button onClick={() => rebuild.mutate(path)}>Rebuild</Button>
          {rebuild.isSuccess && <span className="text-muted">The next thread runs the setup script again.</span>}
        </div>
      </form>
    </>
  )
}
