import { useSuspenseQuery } from "@tanstack/react-query"
import { Dialog, DialogContent, DialogTitle } from "@zehin/ui/dialog"
import { Select } from "@zehin/ui/select"
import { useState } from "react"
import { combinations } from "../api"
import { CombinationForm } from "./combination-form"

export const auto = "auto"
const add = "add"

type Props = {
  value: string | null
  onChange: (value: string) => void
  withAuto?: boolean
  className?: string
  "aria-label"?: string
}

export function CombinationSelect({ value, onChange, withAuto, className, "aria-label": label }: Props) {
  const { data } = useSuspenseQuery(combinations)
  const [adding, setAdding] = useState(false)

  const items = [
    ...(withAuto ? [{ value: auto, label: "Let the coordinator choose" }] : []),
    ...data.map((combination) => ({ value: combination.id, label: combination.name })),
    { value: add, label: "Add combination…" },
  ]

  return (
    <>
      <Select
        aria-label={label}
        className={className}
        items={items}
        value={value}
        placeholder="Choose a combination"
        onValueChange={(next, details) => {
          if (next !== add) return next && onChange(next)

          details.cancel()
          setAdding(true)
        }}
      />

      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent className="max-w-xl">
          <DialogTitle>Add combination</DialogTitle>
          <CombinationForm
            onSaved={(combination) => {
              setAdding(false)
              onChange(combination.id)
            }}
          />
        </DialogContent>
      </Dialog>
    </>
  )
}
