import "@xterm/xterm/css/xterm.css"
import { FitAddon } from "@xterm/addon-fit"
import { Terminal as Xterm } from "@xterm/xterm"
import { useEffect, useRef } from "react"

export function Terminal({ provider, onEnd }: { provider: string; onEnd?: (reason: string) => void }) {
  const host = useRef<HTMLDivElement>(null)
  const ended = useRef(onEnd)
  ended.current = onEnd

  useEffect(() => {
    const terminal = new Xterm({ fontSize: 13, cursorBlink: true, theme: { background: "#111112" } })
    const fit = new FitAddon()

    terminal.loadAddon(fit)
    terminal.open(host.current as HTMLDivElement)
    fit.fit()

    const address = new URL(`/api/providers/${provider}/terminal`, location.href.replace(/^http/, "ws"))
    address.searchParams.set("cols", String(terminal.cols))
    address.searchParams.set("rows", String(terminal.rows))

    const socket = new WebSocket(address)
    socket.binaryType = "arraybuffer"

    const end = (event: CloseEvent) => ended.current?.(event.reason)

    socket.addEventListener("message", (event) => terminal.write(new Uint8Array(event.data as ArrayBuffer)))
    socket.addEventListener("close", end)

    const typing = terminal.onData((typed) => socket.readyState === WebSocket.OPEN && socket.send(typed))
    terminal.focus()

    return () => {
      socket.removeEventListener("close", end)
      typing.dispose()
      socket.close()
      terminal.dispose()
    }
  }, [provider])

  return <div ref={host} className="h-80 overflow-hidden rounded-md bg-[#111112] p-2" />
}
