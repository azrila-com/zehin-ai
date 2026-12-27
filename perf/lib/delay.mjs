import { connect, createServer } from "node:net"

// How many bytes one direction of a connection may hold before the proxy stops reading.
// Without it the proxy would take everything that the server writes at once, and a late
// small answer would wait behind all the bytes of earlier large ones.
const room = 256 * 1024

// A TCP proxy that holds every chunk for half of the round trip in each direction. With
// `megabits` it also lets through no more than that many megabits per second in each
// direction of a connection. It works below TLS, so the browser still speaks HTTP/2 with
// the real server, and the TLS handshake pays the same round trips as on a real network.
export async function createDelay({ host = "127.0.0.1", port, roundTrip = 0, megabits = 0 }) {
  const sockets = new Set()
  const bytes = { down: 0, up: 0 }
  const half = roundTrip / 2
  const perMs = (megabits * 1_000_000) / 8 / 1000

  const server = createServer((client) => {
    const upstream = connect({ host, port })

    for (const socket of [client, upstream]) {
      socket.setNoDelay(true)
      sockets.add(socket)
      socket.on("close", () => sockets.delete(socket))
    }

    pipe(client, upstream, "up")
    pipe(upstream, client, "down")
  })

  function pipe(from, to, direction) {
    const waiting = []
    let held = 0
    let free = 0
    let timer = null

    function send(chunk) {
      if (to.destroyed) return
      if (chunk) to.write(chunk)
      else to.end()
    }

    function flush() {
      timer = null

      while (waiting.length > 0 && waiting[0].due <= performance.now()) {
        const { chunk } = waiting.shift()

        held -= chunk?.length ?? 0
        send(chunk)
      }

      if (held < room && from.isPaused()) from.resume()
      if (waiting.length > 0) timer = setTimeout(flush, Math.max(0, waiting[0].due - performance.now()))
    }

    function hold(chunk) {
      if (chunk) bytes[direction] += chunk.length

      if (half === 0 && perMs === 0) return send(chunk)

      const now = performance.now()
      const size = chunk?.length ?? 0

      // The link is free again when the bytes before this chunk have passed it.
      const start = Math.max(now, free)
      free = perMs > 0 ? start + size / perMs : start

      held += size
      waiting.push({ chunk, due: free + half })

      if (held >= room) from.pause()
      if (!timer) timer = setTimeout(flush, Math.max(0, waiting[0].due - now))
    }

    from.on("data", hold)
    from.on("end", () => hold(null))
    from.on("error", () => to.destroy())
    from.on("close", () => {
      if (waiting.length === 0) to.destroy()
    })
  }

  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve))

  return {
    port: server.address().port,
    bytes,
    // Cuts every open connection, like a network that went away. New connections work.
    drop() {
      for (const socket of sockets) socket.destroy()
    },
    close() {
      for (const socket of sockets) socket.destroy()

      return new Promise((resolve) => server.close(resolve))
    },
  }
}
