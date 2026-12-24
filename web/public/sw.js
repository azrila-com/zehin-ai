self.addEventListener("push", (event) => {
  const alert = event.data.json()

  event.waitUntil(
    self.registration.showNotification(alert.title, { body: alert.body, data: alert.link, icon: "/icon-192.png" }),
  )
})

self.addEventListener("notificationclick", (event) => {
  event.notification.close()
  event.waitUntil(show(event.notification.data))
})

async function show(link) {
  const [open] = await self.clients.matchAll({ type: "window", includeUncontrolled: true })
  if (!open) return self.clients.openWindow(link)

  await open.focus()
  open.postMessage({ link })
}
