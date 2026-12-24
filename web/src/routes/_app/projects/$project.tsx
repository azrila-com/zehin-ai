import { createFileRoute, Outlet } from "@tanstack/react-router"
import { combinations, projectOf, providers } from "../../../api"

export const Route = createFileRoute("/_app/projects/$project")({
  loader: ({ context, params }) =>
    Promise.all([
      context.queryClient.query({ ...projectOf(params.project), staleTime: "static" }),
      context.queryClient.query({ ...combinations, staleTime: "static" }),
      context.queryClient.query({ ...providers, staleTime: "static" }),
    ]),
  component: Outlet,
})
