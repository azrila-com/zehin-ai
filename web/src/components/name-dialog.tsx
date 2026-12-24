import { Button } from "@zehin/ui/button"
import { Dialog, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { Field, FieldLabel } from "@zehin/ui/field"
import { Input } from "@zehin/ui/input"
import type { FormEvent } from "react"

type Props = {
  title: string
  label: string
  start?: string
  open: boolean
  onOpenChange: (open: boolean) => void
  onSave: (name: string) => void
}

export function NameDialog({ title, label, start = "", open, onOpenChange, onSave }: Props) {
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()

    const name = String(new FormData(event.currentTarget).get("name")).trim()
    if (!name) return

    onSave(name)
    onOpenChange(false)
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle>{title}</DialogTitle>
        <form onSubmit={save} className="flex flex-col gap-4">
          <Field name="name">
            <FieldLabel>{label}</FieldLabel>
            <Input required autoFocus defaultValue={start} maxLength={200} />
          </Field>
          <Button type="submit" variant="primary" className="self-end">
            Save
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
