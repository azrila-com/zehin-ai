import { useSuspenseQuery } from "@tanstack/react-query"
import { Button } from "@zehin/ui/button"
import { useState } from "react"
import { alertState, allowAlerts, push, stopAlerts } from "../alerts"
import { api } from "../api"

const texts = {
  desktop: "The desktop app shows a notification while it runs. The system tray is enough.",
  unsupported:
    "This browser cannot receive notifications here. On iPhone and iPad, add Zehin AI to the Home Screen first and open it from there.",
  blocked: "Notifications are blocked for this site. Allow them in the settings of the browser.",
  on: "This device receives notifications.",
  off: "This device receives no notifications.",
}

export function DeviceAlerts() {
  const { data } = useSuspenseQuery(push)
  const subscribe = api.useMutation("put", "/api/push")
  const unsubscribe = api.useMutation("delete", "/api/push")
  const [problem, setProblem] = useState("")
  const state = alertState(data.subscribed)

  async function allow() {
    setProblem("")

    const subscription = await allowAlerts(data.key).catch((error: Error) => setProblem(error.message))
    if (subscription) subscribe.mutate({ body: subscription })
  }

  async function stop() {
    await stopAlerts()
    unsubscribe.mutate({})
  }

  return (
    <div className="flex items-center gap-4">
      <p className="min-w-0 flex-1 text-muted">{problem || texts[state]}</p>

      {state === "off" && (
        <Button variant="primary" onClick={allow}>
          Allow notifications
        </Button>
      )}
      {state === "on" && <Button onClick={stop}>Turn off</Button>}
    </div>
  )
}
