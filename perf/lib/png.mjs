import { crc32, deflateSync } from "node:zlib"

// Draws a picture that looks like a screenshot: flat areas with a few blocks.
// A band of noise sets the size of the file, because noise does not compress.
export function screenshot(random, bytes) {
  const width = 1440
  const height = 900
  const noisy = Math.min(height, Math.ceil(bytes / (width * 3)))
  const row = width * 3 + 1
  const pixels = Buffer.alloc(row * height)

  const background = [random.int(236, 250), random.int(236, 250), random.int(236, 250)]
  const blocks = Array.from({ length: 14 }, () => ({
    left: random.int(0, width - 300),
    top: random.int(0, height - 120),
    width: random.int(120, 520),
    height: random.int(24, 160),
    color: [random.int(20, 230), random.int(20, 230), random.int(20, 230)],
  }))

  for (let y = 0; y < height; y++) {
    const start = y * row + 1

    for (let x = 0; x < width; x++) {
      const block = blocks.find(
        (candidate) =>
          x >= candidate.left &&
          x < candidate.left + candidate.width &&
          y >= candidate.top &&
          y < candidate.top + candidate.height,
      )
      const color = block ? block.color : background

      pixels[start + x * 3] = color[0]
      pixels[start + x * 3 + 1] = color[1]
      pixels[start + x * 3 + 2] = color[2]
    }

    if (y < noisy) {
      for (let index = 0; index < width * 3; index++) pixels[start + index] = random.int(0, 255)
    }
  }

  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0)
  header.writeUInt32BE(height, 4)
  header.set([8, 2, 0, 0, 0], 8)

  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(pixels, { level: 6 })),
    chunk("IEND", Buffer.alloc(0)),
  ])
}

function chunk(type, data) {
  const body = Buffer.concat([Buffer.from(type, "latin1"), data])
  const length = Buffer.alloc(4)
  const sum = Buffer.alloc(4)

  length.writeUInt32BE(data.length)
  sum.writeUInt32BE(crc32(body))

  return Buffer.concat([length, body, sum])
}
