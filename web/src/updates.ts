import type { Versions } from "./api"

type Shell = {
  updater: { check: () => Promise<{ downloadAndInstall: () => Promise<void> } | null> }
  process: { relaunch: () => Promise<void> }
}

declare global {
  interface Window {
    __TAURI__?: Partial<Shell>
  }
}

const { updater, process: app } = window.__TAURI__ ?? {}

export const desktopVersion = navigator.userAgent.match(/ZehinDesktop\/(\S+)/)?.[1]
export const onMac = navigator.userAgent.includes("Macintosh")

export const updateDesktop =
  updater &&
  app &&
  (async () => {
    const update = await updater.check()

    await update?.downloadAndInstall()
    await app.relaunch()
  })

export function updateFor(versions: Versions | undefined) {
  const latest = versions?.latest
  if (!latest) return null

  const serverIsOld = versions.version !== latest.version
  const desktopIsOld = desktopVersion !== undefined && desktopVersion !== latest.version

  return serverIsOld || desktopIsOld ? latest : null
}
