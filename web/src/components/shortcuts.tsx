import { Dialog, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { Kbd } from "@zehin/ui/shortcuts"
import { useEffect } from "react"
import { inDesktopApp } from "../events"
import { onMac } from "../updates"

const mod = onMac ? "Meta" : "Control"

const groups = [
  {
    title: "Everywhere",
    rows: [
      ["mod+k", "Open the command menu"],
      ["?", "Show the keyboard shortcuts"],
      ["mod", "Hold to show the shortcuts beside their buttons"],
      ["g then i", "Go to Inbox"],
      ["escape", "Leave the text field, then close the thread"],
    ],
  },
  {
    title: "Requests",
    rows: [
      ["j k", "Select the next or the previous request"],
      ["1 2 3", "Choose an answer of the selected request"],
      ["space", "Show or hide the details"],
      ["enter", "Write an answer"],
      ["mod+z", "Undo the decision"],
    ],
  },
  {
    title: "Chat and threads",
    rows: [
      ["c", "Write a message"],
      ["enter", "Send the message"],
      ["shift+enter", "Start a new line"],
      ["mod+enter", "Send the answer to a selected part now"],
      ["mod+.", "Stop the step"],
      ["mod+i", "Open or close the side pane"],
    ],
  },
  {
    title: "The message under the pointer, or the last message",
    rows: [
      ["mod+c", "Copy the message or the code"],
      ...(inDesktopApp ? [["mod+r", "Reply"]] : []),
      ["mod+e", "Edit the queued message"],
    ],
  },
  {
    title: "Context",
    rows: [
      ["mod+enter", "Save the text"],
      ["escape", "Cancel the edit"],
    ],
  },
  {
    title: "Image viewer",
    rows: [
      ["+ -", "Zoom in or out"],
      ["0", "Fit the image to the view"],
      ["arrowleft arrowright arrowup arrowdown", "Move the zoomed image"],
      ["arrowleft arrowright", "Show the previous or the next image"],
      ["escape", "Close the viewer"],
    ],
  },
]

export function Shortcuts({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle>Keyboard shortcuts</DialogTitle>

        {groups.map((group) => (
          <section key={group.title} className="flex flex-col gap-1">
            <h3 className="text-muted text-xs">{group.title}</h3>
            <ul>
              {group.rows.map(([keys, text]) => (
                <li key={text} className="flex h-7 items-center justify-between gap-4">
                  {text}
                  <Kbd keys={keys} />
                </li>
              ))}
            </ul>
          </section>
        ))}
      </DialogContent>
    </Dialog>
  )
}

export function selecting() {
  const field = document.activeElement
  const inField =
    (field instanceof HTMLTextAreaElement || field instanceof HTMLInputElement) &&
    field.selectionStart !== field.selectionEnd

  return inField || document.getSelection()?.isCollapsed === false
}

export function useHints() {
  useEffect(() => {
    const page = document.documentElement
    const listening = new AbortController()
    const { signal } = listening
    let timer = 0

    function show(on: boolean) {
      page.toggleAttribute("data-selecting", on && selecting())
      page.toggleAttribute("data-hints", on)
    }

    function hide() {
      clearTimeout(timer)
      show(false)
    }

    function press(event: KeyboardEvent) {
      hide()

      if (event.key === mod) timer = window.setTimeout(() => show(true), 400)
    }

    window.addEventListener("keydown", press, { capture: true, signal })
    window.addEventListener("keyup", hide, { capture: true, signal })
    window.addEventListener("pointerdown", () => clearTimeout(timer), { capture: true, signal })
    window.addEventListener("blur", hide, { signal })

    return () => {
      listening.abort()
      hide()
    }
  }, [])
}
