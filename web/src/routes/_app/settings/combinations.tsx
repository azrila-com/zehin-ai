import { createFileRoute } from "@tanstack/react-router"
import { combinations, providers } from "../../../api"
import { CombinationForm } from "../../../components/combination-form"
import { CombinationList } from "../../../components/combination-list"
import { Heading } from "../../../components/settings-layout"

export const Route = createFileRoute("/_app/settings/combinations")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.query({ ...combinations, staleTime: "static" }),
      context.queryClient.query({ ...providers, staleTime: "static" }),
    ]),
  component: Combinations,
})

function Combinations() {
  return (
    <>
      <Heading title="Model combinations">
        A combination is a provider, a model and an effort level, saved together. Every project can use it.
      </Heading>

      <CombinationList />

      <Heading title="Add combination" />
      <CombinationForm />
    </>
  )
}
