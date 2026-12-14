import { cn } from "@/lib/utils"

// The pill filter row of the list screens: one pressed chip, each with its
// count ("Active 4").
export function Chips<T extends string>({ label, value, options, onChange }: {
  label: string
  value: T
  options: { value: T; label: string; count: number }[]
  onChange: (v: T) => void
}) {
  return (
    <div role="group" aria-label={label} className="flex flex-wrap gap-1.5">
      {options.map((o) => {
        const on = o.value === value
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => onChange(o.value)}
            className={cn(
              "h-8 rounded-full border px-3 text-sm font-semibold transition-colors",
              on
                ? "border-primary bg-primary text-primary-foreground"
                : "border-input bg-card text-ink-body hover:bg-background"
            )}
          >
            {o.label} <span className="tabular-nums">{o.count}</span>
          </button>
        )
      })}
    </div>
  )
}
