import { useQueryClient, useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute, redirect, useNavigate } from "@tanstack/react-router"
import { Button } from "@zehin/ui/button"
import { Stepper, StepperList, StepperPanel, StepperStep } from "@zehin/ui/stepper"
import type { ReactNode } from "react"
import { push } from "../alerts"
import { accounts, api, combinations, connectors, isSignedOut, providers, session, type Wizard } from "../api"
import { CombinationForm } from "../components/combination-form"
import { CombinationList } from "../components/combination-list"
import { DeviceAlerts } from "../components/device-alerts"
import { Directory } from "../components/directory"
import { ProjectForm } from "../components/project-form"
import { ProviderCard } from "../components/provider-card"
import { useEvents } from "../events"

const steps: { name: Wizard; label: string }[] = [
  { name: "providers", label: "Providers" },
  { name: "combinations", label: "Combinations" },
  { name: "connectors", label: "Connectors" },
  { name: "notifications", label: "Notifications" },
  { name: "project", label: "Project" },
]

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
  const { data: clis } = useSuspenseQuery(providers)
  const move = api.useMutation("put", "/api/wizard", {
    onSuccess: () => queryClient.invalidateQueries({ queryKey: session.queryKey }),
  })

  const step = steps.find((candidate) => candidate.name === data.wizard) ?? steps[steps.length - 1]
  const at = steps.indexOf(step)
  const ready = clis.some((provider) => provider.signedIn)

  function go(to: Wizard) {
    return move.mutateAsync({ body: { step: to } })
  }

  return (
    <main className="mx-auto flex min-h-full max-w-2xl flex-col gap-8 p-6 md:pt-12">
      <header className="flex items-baseline justify-between gap-4">
        <span className="font-semibold">Zehin AI</span>
        <span className="text-muted sm:hidden">
          Step {at + 1} of {steps.length} · {step.label}
        </span>
      </header>

      <Stepper
        aria-label="Setup"
        value={step.name}
        onValueChange={(to) => to && move.mutate({ body: { step: to as Wizard } })}
      >
        <StepperList>
          {steps.map((candidate, index) => (
            <StepperStep key={candidate.name} value={candidate.name} disabled={index > at}>
              {candidate.label}
            </StepperStep>
          ))}
        </StepperList>

        <Step
          name="providers"
          title="Sign in to a provider"
          text="A provider is an official command-line tool that runs a model on this server. Sign in to one provider with a subscription or an API key. You can add the other later in Settings."
        >
          <div className="flex flex-col gap-3">
            {clis.map((provider) => (
              <ProviderCard key={provider.name} provider={provider} />
            ))}
          </div>

          <Next hint={ready ? undefined : "Sign in to one provider to continue."} onClick={() => go("combinations")} />
        </Step>

        <Step
          name="combinations"
          title="Model combinations"
          text="A combination is a provider, a model and an effort level, saved together. Each signed-in provider has one. You can add more now or later."
        >
          <CombinationList />
          <CombinationForm />
          <Next onClick={() => go("connectors")} />
        </Step>

        <Step
          name="connectors"
          title="Connectors"
          text="Connect the accounts that your projects use. You can skip this step and connect accounts later in Settings."
        >
          <Directory />
          <Next onClick={() => go("notifications")} />
        </Step>

        <Step
          name="notifications"
          title="Notifications"
          text="Zehin AI can alert this device when a request needs your answer. You can skip this step and allow notifications later in the Settings of a project."
        >
          <DeviceAlerts />
          <Next onClick={() => go("project")} />
        </Step>

        <Step
          name="project"
          title="Create your first project"
          text="A project has one conversation with a coordinator. The coordinator delegates the work to threads."
        >
          <ProjectForm
            onCreated={async (project) => {
              await go("done")
              navigate({ to: "/projects/$project", params: { project: project.id } })
            }}
          />
        </Step>
      </Stepper>

      {move.error && <p className="text-danger">{move.error.detail}</p>}
    </main>
  )
}

function Step({ name, title, text, children }: { name: Wizard; title: string; text: string; children: ReactNode }) {
  return (
    <StepperPanel value={name} className="flex flex-col gap-6">
      <div>
        <h1 className="font-semibold text-lg">{title}</h1>
        <p className="text-muted">{text}</p>
      </div>

      {children}
    </StepperPanel>
  )
}

function Next({ hint, onClick }: { hint?: string; onClick: () => Promise<unknown> }) {
  return (
    <div className="flex items-center gap-3">
      <Button variant="primary" disabled={Boolean(hint)} focusableWhenDisabled onClick={onClick}>
        Continue
      </Button>
      {hint && <p className="text-muted">{hint}</p>}
    </div>
  )
}
