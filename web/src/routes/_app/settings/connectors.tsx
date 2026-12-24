import { createFileRoute } from "@tanstack/react-router"
import { accounts, connectors } from "../../../api"
import { Directory } from "../../../components/directory"
import { Heading } from "../../../components/settings-layout"

export const Route = createFileRoute("/_app/settings/connectors")({
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.query({ ...connectors, staleTime: "static" }),
      context.queryClient.query({ ...accounts, staleTime: "static" }),
    ]),
  component: Connectors,
})

function Connectors() {
  return (
    <>
      <Heading title="Connectors">
        The MCP Directory. Connect an account here. Then select it in the Settings of each project that uses it.
      </Heading>
      <Directory />
    </>
  )
}
