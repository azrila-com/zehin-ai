import {
  type Icon,
  IconBolt,
  IconBook,
  IconBug,
  IconChartBar,
  IconCloud,
  IconCode,
  IconCreditCard,
  IconDatabase,
  IconDeviceDesktop,
  IconDeviceGamepad2,
  IconDeviceMobile,
  IconFlask,
  IconFolder,
  IconLock,
  IconPalette,
  IconPlug,
  IconRobot,
  IconRocket,
  IconServer,
  IconShoppingCart,
  IconStar,
  IconTerminal2,
  IconTool,
  IconWorld,
} from "@tabler/icons-react"
import { Button } from "@zehin/ui/button"
import { Popover, PopoverContent, PopoverTrigger } from "@zehin/ui/popover"
import { RadioTiles } from "@zehin/ui/radio-tiles"
import { Separator } from "@zehin/ui/separator"
import { Tooltip } from "@zehin/ui/tooltip"
import type { Look } from "../api"

const icons: Record<Look["icon"], Icon> = {
  folder: IconFolder,
  code: IconCode,
  terminal: IconTerminal2,
  bug: IconBug,
  rocket: IconRocket,
  server: IconServer,
  database: IconDatabase,
  cloud: IconCloud,
  world: IconWorld,
  mobile: IconDeviceMobile,
  desktop: IconDeviceDesktop,
  plug: IconPlug,
  robot: IconRobot,
  chart: IconChartBar,
  cart: IconShoppingCart,
  card: IconCreditCard,
  lock: IconLock,
  book: IconBook,
  flask: IconFlask,
  palette: IconPalette,
  gamepad: IconDeviceGamepad2,
  tool: IconTool,
  bolt: IconBolt,
  star: IconStar,
}

const tones: Record<Look["color"], string> = {
  gray: "text-muted",
  red: "text-red",
  green: "text-green",
  teal: "text-teal",
  blue: "text-blue",
  purple: "text-purple",
  pink: "text-pink",
}

const shapes = Object.keys(icons) as Look["icon"][]
const colors = Object.keys(tones) as Look["color"][]

export function ProjectIcon({ project }: { project: Look }) {
  const Shape = icons[project.icon]

  return <Shape aria-hidden="true" className={`size-4 shrink-0 ${tones[project.color]}`} />
}

export function IconPicker({ value, onChange }: { value: Look; onChange: (look: Look) => void }) {
  return (
    <Popover>
      <Tooltip text="Choose an icon">
        <PopoverTrigger render={<Button aria-label="Choose an icon" />}>
          <ProjectIcon project={value} />
        </PopoverTrigger>
      </Tooltip>

      <PopoverContent align="start" aria-label="Icon" className="flex flex-col gap-1.5">
        <RadioTiles
          aria-label="Color"
          className="grid-cols-8"
          items={colors}
          value={value.color}
          onValueChange={(color) => onChange({ icon: value.icon, color })}
        >
          {(color) => <span className={`size-3.5 rounded-full bg-current ${tones[color]}`} />}
        </RadioTiles>

        <Separator className="-mx-1.5" />

        <RadioTiles
          aria-label="Icon"
          className="grid-cols-8"
          items={shapes}
          value={value.icon}
          onValueChange={(icon) => onChange({ icon, color: value.color })}
        >
          {(icon) => <ProjectIcon project={{ icon, color: value.color }} />}
        </RadioTiles>
      </PopoverContent>
    </Popover>
  )
}
