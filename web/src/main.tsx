import "@zehin/ui/styles.css"
import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { createRouter, RouterProvider } from "@tanstack/react-router"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { isSignedOut, session } from "./api"
import { routeTree } from "./routeTree.gen"

const queryClient = new QueryClient({
  queryCache: new QueryCache({ onError: leaveWhenSignedOut }),
  mutationCache: new MutationCache({ onError: leaveWhenSignedOut }),
  defaultOptions: {
    queries: {
      retry: (failures, error) => failures < 2 && error instanceof Error,
    },
  },
})

const router = createRouter({
  routeTree,
  context: { queryClient },
  defaultPreload: "intent",
  defaultPreloadStaleTime: 0,
})

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router
  }
}

navigator.serviceWorker?.addEventListener("message", (event) => {
  const { link } = event.data as { link?: string }
  if (link) router.history.push(link)
})

window.addEventListener("zehin-alert", () => {
  const link = sessionStorage.getItem("alert")
  if (link) router.history.push(link)
})

function leaveWhenSignedOut(error: unknown) {
  if (!isSignedOut(error) || !queryClient.getQueryData(session.queryKey)) return

  queryClient.clear()
  router.navigate({ to: "/sign-in" })
}

createRoot(document.getElementById("root") as HTMLElement).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
