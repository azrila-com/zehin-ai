import { createFileRoute, Link, Outlet } from "@tanstack/react-router"
import { SettingsLayout, sectionLink, settings } from "../../components/settings-layout"

export const Route = createFileRoute("/_app/settings")({
  component: Settings,
})

function Settings() {
  return (
    <SettingsLayout
      title="Settings"
      nav={settings.map((section) => (
        <Link key={section.to} to={section.to} className={sectionLink}>
          {section.label}
        </Link>
      ))}
    >
      <Outlet />
    </SettingsLayout>
  )
}
