import { existsSync, readFileSync } from "node:fs"
import { basename, join } from "node:path"

// Reads the source maps of a build, so that a place in a bundled file can be named by the
// package that it came from. Only what the profile needs: no dependency, no names.

const digits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
const numberOf = new Map([...digits].map((digit, index) => [digit, index]))

// The mappings of a source map: per generated line, the segments [column, source index], sorted by column.
function decode(mappings) {
  const lines = []
  let source = 0
  let line = []
  let column = 0
  let field = 0
  let value = 0
  let shift = 0
  let segment = []

  const close = () => {
    if (segment.length > 0) {
      column += segment[0]
      if (segment.length > 1) source += segment[1]

      line.push([column, segment.length > 1 ? source : -1])
    }

    segment = []
    field = 0
  }

  for (const sign of mappings) {
    if (sign === ",") {
      close()
    } else if (sign === ";") {
      close()
      lines.push(line)
      line = []
      column = 0
    } else {
      const part = numberOf.get(sign)

      value += (part & 31) << shift

      if (part & 32) {
        shift += 5
      } else {
        segment[field++] = value & 1 ? -(value >> 1) : value >> 1
        value = 0
        shift = 0
      }
    }
  }

  close()
  lines.push(line)

  return lines
}

// The package of a source path: "react-dom", "@tanstack/react-query", "web" for the app, "ui" for the shared components.
export function packageOf(path) {
  const inside = path.split("node_modules/").at(-1)

  if (path.includes("node_modules/")) {
    const [first, second] = inside.split("/")

    return first.startsWith("@") ? `${first}/${second}` : first
  }

  if (/(^|\/)ui\/src\//.test(path)) return "ui"
  if (/(^|\/)src\//.test(path)) return "web"

  return path
}

export function openMaps(folder) {
  const maps = new Map()

  function mapOf(address) {
    if (!URL.canParse(address)) return null

    const name = basename(new URL(address).pathname)

    if (!maps.has(name)) {
      const path = join(folder, `${name}.map`)
      const map = existsSync(path) ? JSON.parse(readFileSync(path, "utf8")) : null

      maps.set(name, map && { sources: map.sources, lines: decode(map.mappings) })
    }

    return maps.get(name)
  }

  return {
    // The source file of a place in a generated file. Lines and columns count from zero.
    sourceOf(address, line, column) {
      if (!address) return null

      const map = mapOf(address)
      const segments = map?.lines[line]

      if (!segments || segments.length === 0) return null

      let low = 0
      let high = segments.length - 1

      while (low < high) {
        const middle = (low + high + 1) >> 1

        if (segments[middle][0] <= column) low = middle
        else high = middle - 1
      }

      const [, source] = segments[low]

      return source < 0 ? null : map.sources[source]
    },
  }
}
