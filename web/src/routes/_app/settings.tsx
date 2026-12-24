import { createFileRoute, Link, Outlet } from "@tanstack/react-router"
import { SettingsLayout, sectionLink } from "../../components/settings-layout"

export const Route = createFileRoute("/_app/settings")({
  component: Settings,
})

function Settings() {
  return (
    <SettingsLayout
      title="Settings"
      nav={
        <>
          <Link to="/settings/providers" className={sectionLink}>
            Providers
          </Link>
          <Link to="/settings/combinations" className={sectionLink}>
            Model combinations
          </Link>
          <Link to="/settings/connectors" className={sectionLink}>
            Connectors
          </Link>
          <Link to="/settings/profile" className={sectionLink}>
            Profile
          </Link>
          <Link to="/settings/devices" className={sectionLink}>
            Devices
          </Link>
          <Link to="/settings/updates" className={sectionLink}>
            Updates
          </Link>
        </>
      }
    >
      <Outlet />
    </SettingsLayout>
  )
}
