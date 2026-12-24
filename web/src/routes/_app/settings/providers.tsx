import { useSuspenseQuery } from "@tanstack/react-query"
import { createFileRoute } from "@tanstack/react-router"
import { providers } from "../../../api"
import { ProviderCard } from "../../../components/provider-card"
import { Heading } from "../../../components/settings-layout"

export const Route = createFileRoute("/_app/settings/providers")({
  loader: ({ context }) => context.queryClient.query({ ...providers, staleTime: "static" }),
  component: Providers,
})

function Providers() {
  const { data } = useSuspenseQuery(providers)

  return (
    <>
      <Heading title="Providers">
        A provider is an official command-line tool that runs a model on this server. Nothing updates without your
        action.
      </Heading>

      {data.map((provider) => (
        <ProviderCard key={provider.name} provider={provider} />
      ))}
    </>
  )
}
