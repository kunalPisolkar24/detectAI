import { memo } from "react"

import { cn } from "@/lib/utils"

import { getAnalysisVerdictConfig } from "../../utils/formatting"
import type { VerdictChipProps } from "./interfaces"

const CHIP_BORDER_CLASS = {
  AI: "border-purple-500/30",
  Human: "border-emerald-500/30",
} as const

export const VerdictChip = memo(function VerdictChip({ label }: VerdictChipProps) {
  const config = getAnalysisVerdictConfig(label)

  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-2.5 rounded-full border px-4 py-1.5",
        CHIP_BORDER_CLASS[label]
      )}
    >
      <span className={cn("size-3 rounded-xs", config.dotClassName)} />
      <span
        className={cn(
          "translate-y-px font-display text-lg leading-none font-medium tracking-wide uppercase",
          config.textClassName
        )}
      >
        {label}
      </span>
    </span>
  )
})
