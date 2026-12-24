import { createFileRoute, Outlet } from "@tanstack/react-router"

export const Route = createFileRoute("/_auth")({
  component: Auth,
})

function Auth() {
  return (
    <main className="grid min-h-full place-items-center p-6">
      <div className="flex w-full max-w-xs flex-col gap-6">
        <span className="font-semibold">Zehin AI</span>
        <Outlet />
      </div>
    </main>
  )
}
