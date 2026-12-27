import { IconCheck, IconCopy } from "@tabler/icons-react"
import { Button } from "@zehin/ui/button"
import { ImageViewerTrigger } from "@zehin/ui/image-viewer"
import { Tooltip } from "@zehin/ui/tooltip"
import { type ComponentProps, createContext, useContext, useRef, useState } from "react"
import ReactMarkdown from "react-markdown"
import remarkGfm from "remark-gfm"

const Linked = createContext(false)

const parts = { pre: CodeBlock, a: OutsideLink, img: Picture }

export function Markdown({ text }: { text: string }) {
  return (
    <div className="markdown min-w-0 select-text">
      <ReactMarkdown remarkPlugins={[remarkGfm]} components={parts}>
        {text}
      </ReactMarkdown>
    </div>
  )
}

export function CopyButton({ read, label = "Copy" }: { read: () => string; label?: string }) {
  const [copied, setCopied] = useState(false)

  async function copy() {
    await navigator.clipboard.writeText(read())

    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }

  return (
    <Tooltip text="Copy" shortcut="mod+c">
      <Button variant="ghost" size="icon" data-action="copy" aria-label={copied ? "Copied" : label} onClick={copy}>
        {copied ? <IconCheck aria-hidden="true" /> : <IconCopy aria-hidden="true" />}
      </Button>
    </Tooltip>
  )
}

function CodeBlock({ children }: ComponentProps<"pre">) {
  const code = useRef<HTMLPreElement>(null)

  return (
    <div data-code="" className="group/code relative">
      <pre ref={code}>{children}</pre>
      <div className="absolute top-1 right-1 opacity-0 transition-opacity focus-within:opacity-100 group-hover/code:opacity-100 pointer-coarse:opacity-100">
        <CopyButton label="Copy the code" read={() => code.current?.textContent ?? ""} />
      </div>
    </div>
  )
}

function OutsideLink({ href, children }: ComponentProps<"a">) {
  return (
    <a href={href} target="_blank" rel="noreferrer">
      <Linked value={true}>{children}</Linked>
    </a>
  )
}

function Picture({ src, alt, title }: ComponentProps<"img">) {
  const linked = useContext(Linked)
  const [broken, setBroken] = useState<string>()
  const image = <img src={src} alt={alt} title={title} onError={() => setBroken(src)} />

  if (!src || linked || broken === src) return image

  return (
    <ImageViewerTrigger
      pictures={[{ name: alt ?? "", address: src }]}
      aria-label={alt ? `Open ${alt}` : "Open the image"}
      className="block w-fit max-w-full cursor-default outline-ink outline-offset-2 hover:opacity-85 focus-visible:outline-2"
    >
      {image}
    </ImageViewerTrigger>
  )
}
