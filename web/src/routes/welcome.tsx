import { useQueryClient, useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import type { ReactNode } from "react"
import { push } from "../alerts"
import { accounts, api, combinations, connectors, isSignedOut, providers, session, type Wizard } from "../api"
import { CombinationForm } from "../components/combination-form"
import { CombinationList } from "../components/combination-list"
import { DeviceAlerts } from "../components/device-alerts"
import { Directory } from "../components/directory"
import { ProjectForm } from "../components/project-form"
import { ProviderCard } from "../components/provider-card"
import { Heading } from "../components/settings-layout"
import { useEvents } from "../events"

const steps: Wizard[] = ["providers", "combinations", "connectors", "notifications", "project"]

export const Route = createFileRoute("/welcome")({
  beforeLoad: async ({ context }) => {
    const { wizard } = await context.queryClient.query({ ...session, staleTime: "static" }).catch((error) => {
      if (isSignedOut(error)) throw redirect({ to: "/sign-in" })
      throw error
    })

    if (wizard === "done") throw redirect({ to: "/" })
  },
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.query({ ...providers, staleTime: "static" }),
      context.queryClient.query({ ...combinations, staleTime: "static" }),
      context.queryClient.query({ ...connectors, staleTime: "static" }),
      context.queryClient.query({ ...accounts, staleTime: "static" }),
      context.queryClient.query({ ...push, staleTime: "static" }),
    ]),
  component: Welcome,
})

function Welcome() {
  useEvents()

  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data } = useSuspenseQuery(session)
  const move = api.useMutation("put", "/api/wizard", {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: session.queryKey }),
  })

  const step = steps.includes(data.wizard) ? data.wizard : "project"
  const next = steps[steps.indexOf(step) + 1]

  return (
    <main className="mx-auto flex min-h-full max-w-2xl flex-col gap-6 p-6">
      <div>
        <span className="font-semibold">Zehin AI</span>
        <p className="text-muted">
          Step {steps.indexOf(step) + 1} of {steps.length}
        </p>
      </div>

      {step === "providers" && (
        <Providers>
          <Next label="Continue" onClick={() => move.mutateAsync({ body: { step: "combinations" } })} />
        </Providers>
      )}

      {step === "combinations" && (
        <>
          <Heading title="Model combinations">
            A combination is a provider, a model and an effort level, saved together. Each signed-in provider has one.
            You can add more now or later.
          </Heading>
          <CombinationList />
          <CombinationForm />
          <Next label="Continue" onClick={() => move.mutateAsync({ body: { step: next } })} />
        </>
      )}

      {step === "connectors" && (
        <>
          <Heading title="Connectors">
            Connect the accounts that your projects use. You can skip this step and connect accounts later in Settings.
          </Heading>
          <Directory />
          <Next label="Continue" onClick={() => move.mutateAsync({ body: { step: next } })} />
        </>
      )}

      {step === "notifications" && (
        <>
          <Heading title="Notifications">
            Zehin AI can alert this device when a request needs your answer. You can skip this step and allow
            notifications later in the Settings of a project.
          </Heading>
          <DeviceAlerts />
          <Next label="Continue" onClick={() => move.mutateAsync({ body: { step: next } })} />
        </>
      )}

      {step === "project" && (
        <>
          <Heading title="Create your first project">
            A project has one conversation with a coordinator. The coordinator delegates the work to threads.
          </Heading>
          <ProjectForm
            onCreated={async (project) => {
              await move.mutateAsync({ body: { step: "done" } })
              navigate({ to: "/projects/$project", params: { project: project.id } })
            }}
          />
        </>
      )}

      {move.error && <p className="text-danger">{move.error.detail}</p>}
    </main>
  )
}

function Providers({ children }: { children: ReactNode }) {
  const { data } = useSuspenseQuery(providers)

  return (
    <>
      <Heading title="Install a provider and sign in">
        A provider is an official command-line tool that runs a model on this server. One provider is required. You can
        add the second later in Settings.
      </Heading>

      {data.map((provider) => (
        <ProviderCard key={provider.name} provider={provider} />
      ))}

      {children}
    </>
  )
}

function Next({ label, onClick }: { label: string; onClick: () => Promise<unknown> }) {
  return (
    <Button variant="primary" className="self-start" onClick={onClick}>
      {label}
    </Button>
  )
}
