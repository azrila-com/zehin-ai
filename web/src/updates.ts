import type { Versions } from "./api"

export const desktopVersion = navigator.userAgent.match(/ZehinDesktop\/(\S+)/)?.[1]
export const onMac = navigator.userAgent.includes("Macintosh")

export function updateFor(versions: Versions | undefined) {
  const latest = versions?.latest
  if (!latest) return null

  const serverIsOld = versions.version !== latest.version
  const desktopIsOld = desktopVersion !== undefined && desktopVersion !== latest.version

  return serverIsOld || desktopIsOld ? latest : null
}
