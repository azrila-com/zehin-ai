import { Dialog, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { Kbd } from "@zehin/ui/shortcuts"

const groups = [
  {
    title: "Everywhere",
    rows: [
      ["mod+k", "Open the command menu"],
      ["?", "Show the keyboard shortcuts"],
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
    title: "Context",
    rows: [
      ["mod+enter", "Save the text"],
      ["escape", "Cancel the edit"],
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
