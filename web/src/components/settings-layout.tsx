import type { ReactNode } from "react"

export const sectionLink =
  "rounded-md px-2 py-1 text-muted hover:bg-hover data-[status=active]:bg-hover data-[status=active]:text-ink"

export const settings = [
  { to: "/settings/providers", label: "Providers" },
  { to: "/settings/combinations", label: "Model combinations" },
  { to: "/settings/connectors", label: "Connectors" },
  { to: "/settings/profile", label: "Profile" },
  { to: "/settings/devices", label: "Devices" },
  { to: "/settings/updates", label: "Updates" },
] as const

export function SettingsLayout({ title, nav, children }: { title: string; nav: ReactNode; children: ReactNode }) {
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6 p-6 md:flex-row md:gap-10">
      <nav className="flex shrink-0 flex-col gap-0.5 md:w-44">
        <h1 className="truncate px-2 pb-2 font-semibold">{title}</h1>
        {nav}
      </nav>

      <section className="flex min-w-0 flex-1 flex-col gap-4">{children}</section>
    </div>
  )
}

export function Heading({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div>
      <h2 className="font-semibold">{title}</h2>
      {children && <p className="text-muted">{children}</p>}
    </div>
  )
}
