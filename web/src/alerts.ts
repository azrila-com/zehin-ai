import { api } from "./api"
import { inDesktopApp } from "./events"

export const push = api.queryOptions("get", "/api/push")

export type AlertState = "desktop" | "unsupported" | "blocked" | "on" | "off"

export function alertState(subscribed: boolean): AlertState {
  if (inDesktopApp) return "desktop"

  if (!("serviceWorker" in navigator) || !("PushManager" in window) || !("Notification" in window)) return "unsupported"
  if (Notification.permission === "denied") return "blocked"

  return subscribed && Notification.permission === "granted" ? "on" : "off"
}

export async function allowAlerts(key: string) {
  if ((await Notification.requestPermission()) !== "granted") return null

  const worker = await navigator.serviceWorker.register("/sw.js")
  await navigator.serviceWorker.ready

  const subscription = await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key })
  const { endpoint, keys } = subscription.toJSON()

  return { endpoint: endpoint ?? "", p256dh: keys?.p256dh ?? "", auth: keys?.auth ?? "" }
}

export async function stopAlerts() {
  const worker = await navigator.serviceWorker.getRegistration()
  const subscription = await worker?.pushManager.getSubscription()

  await subscription?.unsubscribe()
}
