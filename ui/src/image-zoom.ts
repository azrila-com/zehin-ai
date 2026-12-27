import { announce, createViewport, definePrimitive, live, type Viewport } from "@ui-sdk/core"

type Point = { x: number; y: number }

type TrackpadPinch = UIEvent & { scale: number; clientX: number; clientY: number }

type Options = { onOutsidePress?: (event: MouseEvent) => void }

type State = { viewport: Viewport; fit: number; status: "loading" | "ready" | "failed" }

const limit = 8
const margin = 16
const step = 1.5
const stride = 80
const unplaced = { viewport: { x: 0, y: 0, zoom: 1 }, fit: 1 }

export const imageZoom = definePrimitive({
  name: "image-viewer",
  options: { onOutsidePress: "callback" },
  state: (_options: Options): State => ({ ...unplaced, status: "loading" }),
  live: ["viewport"],
  api: (context) => {
    let smoothing = 0
    let pressed = false

    const viewport = createViewport(context, {
      key: "viewport",
      surface: () => context.element("frame"),
      minZoom: () => context.store.get().fit,
      maxZoom: () => Math.max(limit, context.store.get().fit),
      set: (value, { reason }) => {
        if (context.store.get().status !== "ready") return false
        if (reason !== "imperative") smooth(false)

        context.store.set({ viewport: bound(value) })

        return true
      },
    })

    context.onDestroy(() => clearTimeout(smoothing))

    function measure() {
      const frame = context.element("frame")
      const image = context.element("image") as HTMLImageElement | undefined
      if (!frame || !image) return null

      const room = { width: frame.clientWidth, height: frame.clientHeight }
      const width = image.naturalWidth || image.offsetWidth || 1
      const height = image.naturalHeight || image.offsetHeight || 1
      const wide = Math.max(room.width - 2 * margin, 1) / width
      const tall = Math.max(room.height - 2 * margin, 1) / height

      return { room, width, height, fit: Math.min(1, wide, tall) }
    }

    function bound(value: Viewport): Viewport {
      const measured = measure()
      if (!measured) return value

      const along = (room: number, length: number, at: number) =>
        Math.round(length <= room ? (room - length) / 2 : Math.min(0, Math.max(room - length, at)))

      return {
        x: along(measured.room.width, measured.width * value.zoom, value.x),
        y: along(measured.room.height, measured.height * value.zoom, value.y),
        zoom: value.zoom,
      }
    }

    function place(fitted: boolean) {
      const { fit, viewport: now } = context.store.get()
      const next = measure()?.fit ?? 1
      const zoom = fitted || now.zoom <= fit ? next : Math.max(now.zoom, next)

      context.store.set({ fit: next, viewport: bound({ ...now, zoom }) })
    }

    function smooth(on: boolean) {
      clearTimeout(smoothing)
      context.element("world")?.toggleAttribute("data-smooth", on)

      if (on) smoothing = window.setTimeout(smooth, 200, false)
    }

    function zoom(factor: number) {
      const now = viewport.get().zoom
      const next = now * factor
      const passesFullSize = (now < 1 && next > 1) || (now > 1 && next < 1)

      smooth(true)
      viewport.zoomTo(passesFullSize ? 1 : next)
      say()
    }

    function say() {
      announce(`Zoom ${Math.round(viewport.get().zoom * 100)}%`)
    }

    const api = {
      viewport,

      show() {
        context.store.set({ status: "ready" })
        place(true)
      },

      resize() {
        place(false)
      },

      fit() {
        smooth(true)
        place(true)
        say()
      },

      zoomIn() {
        zoom(step)
      },

      zoomOut() {
        zoom(1 / step)
      },

      fitted() {
        const { fit, viewport: now } = context.store.get()

        return now.zoom <= fit
      },

      movable({ zoom }: Viewport) {
        const measured = measure()
        if (!measured) return false

        return measured.width * zoom > measured.room.width || measured.height * zoom > measured.room.height
      },

      covers({ x, y }: Point) {
        const box = context.element("image")?.getBoundingClientRect()
        if (!box || context.store.get().status !== "ready") return false

        return box.left <= x && x <= box.right && box.top <= y && y <= box.bottom
      },

      press(event: MouseEvent) {
        if (event.detail !== 1) return

        pressed = true

        if (!api.covers({ x: event.clientX, y: event.clientY })) context.options().onOutsidePress?.(event)
      },

      pressTwice(event: MouseEvent) {
        const at = { x: event.clientX, y: event.clientY }
        if (!pressed || !api.covers(at)) return

        smooth(true)

        if (api.fitted()) viewport.zoomTo(Math.max(1, context.store.get().fit * 2), at)
        else place(true)

        say()
      },

      wheel(event: WheelEvent) {
        const unit = event.deltaMode === WheelEvent.DOM_DELTA_PIXEL ? 0.002 : 0.05
        const turn = Math.max(-1, Math.min(1, -event.deltaY * unit * (event.ctrlKey ? 10 : 1)))

        event.preventDefault()
        viewport.zoomBy(2 ** turn, { x: event.clientX, y: event.clientY }, { reason: "wheel", event })
      },

      keydown(event: KeyboardEvent) {
        if (event.ctrlKey || event.metaKey || event.altKey || context.store.get().status !== "ready") return

        if (event.key === "+" || event.key === "=") api.zoomIn()
        else if (event.key === "-" || event.key === "_") api.zoomOut()
        else if (event.key === "0") api.fit()
        else if (event.key === "ArrowLeft") viewport.panBy(stride, 0)
        else if (event.key === "ArrowRight") viewport.panBy(-stride, 0)
        else if (event.key === "ArrowUp") viewport.panBy(0, stride)
        else if (event.key === "ArrowDown") viewport.panBy(0, -stride)
        else return

        event.preventDefault()
      },
    }

    return api
  },
  slots: (slot) => ({
    root: slot({
      attrs: () => ({ tabindex: "-1" }),
      on: { keydown: (event, { api }) => api.keydown(event) },
    }),
    bar: slot<object, { percent: number; idle: boolean; fitted: boolean; largest: boolean }>({
      state: ({ viewport, fit, status }) => ({
        percent: Math.round(viewport.zoom * 100),
        idle: status !== "ready",
        fitted: viewport.zoom <= fit,
        largest: viewport.zoom >= Math.max(limit, fit),
      }),
    }),
    frame: slot<object, { status: State["status"] }>({
      state: ({ status }) => ({ status }),
      live: live((state, { api }) => ({ "data-movable": api.movable(state.viewport) ? "" : undefined })),
      on: {
        pointerdown: (event, { api }) => api.viewport.pointerdown(event),
        wheel: (event, { api }) => api.wheel(event),
        click: (event, { api }) => api.press(event),
        dblclick: (event, { api }) => api.pressTwice(event),
      },
      bind: (el, { api }) => {
        const resizes = new ResizeObserver(() => api.resize())
        const listening = new AbortController()
        const fingers = new Set<number>()
        let before = 1

        function finger(event: PointerEvent) {
          if (event.pointerType !== "touch") return

          if (event.type === "pointerdown") fingers.add(event.pointerId)
          else fingers.delete(event.pointerId)
        }

        function trackpadPinch(event: Event) {
          const { scale, clientX, clientY } = event as TrackpadPinch
          if (fingers.size > 0) return

          event.preventDefault()

          if (event.type === "gesturestart") before = api.viewport.get().zoom
          else api.viewport.zoomTo(before * scale, { x: clientX, y: clientY }, { reason: "pinch", event })
        }

        resizes.observe(el)

        for (const type of ["pointerdown", "pointerup", "pointercancel"] as const) {
          el.addEventListener(type, finger, { signal: listening.signal })
        }
        for (const type of ["gesturestart", "gesturechange"]) {
          el.addEventListener(type, trackpadPinch, { signal: listening.signal })
        }

        return () => {
          resizes.disconnect()
          listening.abort()
        }
      },
    }),
    world: slot({
      attrs: ({ status }) => ({ "data-ready": status === "ready" ? "" : undefined }),
      live: live((state, { api }) => ({ style: api.viewport.style(state) })),
    }),
    image: slot({
      attrs: () => ({ draggable: "false" }),
      on: {
        load: (_event, { api }) => api.show(),
        error: (_event, { store }) => store.set({ status: "failed" }),
      },
      bind: (el, { api, store }) => {
        const image = el as HTMLImageElement

        if (image.complete && image.naturalWidth > 0) api.show()
        else store.set({ ...unplaced, status: "loading" })
      },
    }),
  }),
})
