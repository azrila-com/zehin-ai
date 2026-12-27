import { bindDrag, createLocalStorage } from "@ui-sdk/core"
import {
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
  type ReactNode,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react"
import { cn } from "./cn"

type Props = {
  edge: "left" | "right"
  saveAs: string
  defaultWidth: number
  minWidth: number
  maxWidth?: number
  reserve: number
  disabled?: boolean
  onCollapse?: () => void | Promise<void>
  "aria-label": string
  className?: string
  children: ReactNode
}

const step = 16
const largeStep = 64
const snap = 12

const sides = {
  left: {
    pane: "md:border-l",
    collapsed: "md:-ml-(--pane-width)",
    handle: "-left-[3px] after:left-px pointer-coarse:-left-3 pointer-coarse:after:left-2.5",
  },
  right: {
    pane: "md:border-r",
    collapsed: "md:-mr-(--pane-width)",
    handle: "-right-[3px] after:right-px pointer-coarse:-right-3 pointer-coarse:after:right-2.5",
  },
}

export function Resizable({
  edge,
  saveAs,
  defaultWidth,
  minWidth,
  maxWidth = Number.POSITIVE_INFINITY,
  reserve,
  disabled,
  onCollapse,
  "aria-label": label,
  className,
  children,
}: Props) {
  const id = useId()
  const pane = useRef<HTMLElement>(null)
  const stop = useRef<() => void>(null)
  const [storage] = useState(() => createLocalStorage(saveAs))
  const [width, setWidth] = useState(() =>
    fit(Number.parseInt(storage.get() ?? "", 10) || defaultWidth, minWidth, maxWidth),
  )
  const [space, setSpace] = useState(0)
  const [draft, setDraft] = useState<number | null>(null)
  const [collapsing, setCollapsing] = useState(false)

  const max = Math.max(minWidth, Math.min(maxWidth, Math.max(defaultWidth, space - reserve)))
  const live = collapsing ? minWidth : (draft ?? width)
  const shown = Math.min(live, max)
  const outward = edge === "left" ? -1 : 1
  const side = sides[edge]

  useLayoutEffect(() => {
    const parent = pane.current?.parentElement
    if (!parent) return

    const measure = () => setSpace(parent.clientWidth)
    const observer = new ResizeObserver(measure)

    measure()
    observer.observe(parent)

    return () => observer.disconnect()
  }, [])

  useLayoutEffect(() => {
    if (disabled) return

    return () => {
      stop.current?.()
      stop.current = null
      setDraft(null)
      setCollapsing(false)
    }
  }, [disabled])

  function commit(next: number) {
    const fitted = fit(next, minWidth, max)

    setWidth(fitted)
    storage.set(String(fitted))
  }

  function press(event: PointerEvent<HTMLHRElement>) {
    if (event.button !== 0 || !pane.current) return

    event.preventDefault()

    const start = pane.current.getBoundingClientRect().width
    const origin = event.clientX
    let next: number | undefined
    let collapses = false

    stop.current?.()
    stop.current = bindDrag(event.currentTarget, event.nativeEvent, {
      cancelOnEscape: true,
      onMove: ({ x }) => {
        const wanted = start + (x - origin) * outward

        collapses = Boolean(onCollapse) && wanted < minWidth / 2
        next = fit(Math.abs(wanted - defaultWidth) <= snap ? defaultWidth : wanted, minWidth, max)

        setCollapsing(collapses)
        setDraft(next)
      },
      onEnd: async (end, canceled) => {
        stop.current = null
        setDraft(null)

        try {
          if (collapses && !canceled) await onCollapse?.()
          else if (next !== undefined && !collapses && (!canceled || end.type === "pointercancel")) commit(next)
        } finally {
          setCollapsing(false)
        }
      },
    })

    setDraft(Math.round(start))
  }

  function pressKey(event: KeyboardEvent<HTMLHRElement>) {
    if (event.altKey || event.ctrlKey || event.metaKey) return

    const by = (event.shiftKey ? largeStep : step) * outward
    const moves: Record<string, number> = { ArrowRight: shown + by, ArrowLeft: shown - by, Home: minWidth, End: max }
    const next = moves[event.key]
    if (next === undefined) return

    event.preventDefault()
    commit(next)
  }

  const handle = !disabled && (
    <hr
      aria-label={label}
      aria-orientation="vertical"
      aria-controls={id}
      aria-valuenow={shown}
      aria-valuemin={minWidth}
      aria-valuemax={max}
      tabIndex={0}
      data-resizing={draft === null ? undefined : ""}
      className={cn(
        "pointer-events-auto absolute inset-y-0 z-10 h-auto w-2 cursor-col-resize touch-none border-0 outline-none max-md:hidden pointer-coarse:w-6",
        "after:absolute after:inset-y-0 after:w-[3px] after:transition-colors hover:after:bg-edge hover:after:delay-150 focus-visible:after:bg-ink data-resizing:after:bg-edge motion-reduce:after:transition-none",
        side.handle,
      )}
      onPointerDown={press}
      onKeyDown={pressKey}
      onDoubleClick={() => commit(defaultWidth)}
    />
  )

  return (
    <aside
      ref={pane}
      id={id}
      style={
        {
          "--pane-width": `${live}px`,
          "--pane-max": `max(${defaultWidth}px, calc(100% - ${reserve}px))`,
        } as CSSProperties
      }
      className={cn(
        "relative border-line",
        side.pane,
        !disabled && "md:w-(--pane-width) md:max-w-(--pane-max)",
        collapsing && "md:pointer-events-none md:opacity-0",
        collapsing && side.collapsed,
        className,
      )}
    >
      {edge === "left" && handle}
      {children}
      {edge === "right" && handle}
    </aside>
  )
}

function fit(width: number, min: number, max: number) {
  return Math.round(Math.min(Math.max(width, min), max))
}
