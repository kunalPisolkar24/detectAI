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
        "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-1",
        CHIP_BORDER_CLASS[label]
      )}
    >
      <span className={cn("size-1.5 rounded-full", config.dotClassName)} />
      <span
        className={cn(
          "font-display text-sm leading-none font-medium tracking-wide uppercase",
          config.textClassName
        )}
      >
        {label}
      </span>
    </span>
  )
})
