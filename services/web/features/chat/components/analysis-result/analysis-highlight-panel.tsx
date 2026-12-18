"use client"

import { memo, useMemo, useState } from "react"
import { ChevronDownIcon, HighlighterIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { GlassPanel } from "@/components/ui/glass-panel"
import { IconTile } from "@/components/ui/icon-tile"
import { cn } from "@/lib/utils"

import { formatPercentage } from "../../utils/formatting"
import { buildHighlightedTextSegments } from "../../utils/highlighted-text"
import type { AnalysisHighlightPanelProps } from "./interfaces"

const COLLAPSE_THRESHOLD = 600

const LEGEND_ITEMS = [
  { label: "AI-Likely", dotClassName: "bg-purple-500" },
  { label: "Human-Likely", dotClassName: "bg-emerald-500" },
] as const

export const AnalysisHighlightPanel = memo(function AnalysisHighlightPanel({
  sourceText,
  highlights,
}: AnalysisHighlightPanelProps) {
  const canCollapse = sourceText.length > COLLAPSE_THRESHOLD
  const [isExpanded, setIsExpanded] = useState(!canCollapse)

  const segments = useMemo(
    () => buildHighlightedTextSegments(sourceText, highlights),
    [sourceText, highlights]
  )

  if (!sourceText || highlights.length === 0 || segments.length === 0) {
    return null
  }

  const isCollapsed = canCollapse && !isExpanded

  return (
    <GlassPanel
      elevated
      tinted
      panel
      className="relative w-full max-w-188 overflow-hidden"
    >
      <span
        aria-hidden="true"
        className="absolute inset-x-3 top-0 h-px bg-gradient-to-r from-transparent via-black/10 to-transparent dark:via-white/35"
      />
      <div className="flex flex-col gap-4 px-4 py-4 sm:px-5">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
          <div className="flex items-start gap-3">
            <IconTile icon={HighlighterIcon} tone="purple" size="sm" bordered />
            <div className="flex flex-col gap-1">
              <h3 className="font-display text-xl leading-none font-medium tracking-wide">
                Chunk-Level View
              </h3>
              <p className="text-sm text-muted-foreground">
                Highlighted passages follow the final chunk-level confidence map.
              </p>
            </div>
          </div>
          <ul className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
            {LEGEND_ITEMS.map((item) => (
              <li
                key={item.label}
                className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground"
              >
                <span className={cn("size-1.5 rounded-full", item.dotClassName)} />
                {item.label}
              </li>
            ))}
          </ul>
        </div>

        <div
          className={cn(
            "relative rounded-xl border border-border bg-muted/50 p-4",
            isCollapsed && "max-h-64 overflow-hidden"
          )}
        >
          <p className="font-editorial text-[15px] leading-7 break-words whitespace-pre-wrap text-foreground">
            {segments.map((segment, index) => {
              if (segment.tone === "plain") {
                return <span key={index}>{segment.text}</span>
              }

              const isAI = segment.tone === "AI"

              return (
                <span
                  key={index}
                  title={`AI confidence ${formatPercentage(segment.aiConfidence ?? 0)}`}
                  className={cn(
                    "rounded-md border px-1 py-0.5",
                    isAI
                      ? "border-purple-500/20 bg-purple-500/10 text-purple-700 dark:text-purple-300"
                      : "border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
                  )}
                >
                  {segment.text}
                </span>
              )
            })}
          </p>
          {isCollapsed ? (
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-x-0 bottom-0 h-20 bg-gradient-to-t from-background via-background/80 to-transparent dark:from-black dark:via-black/80"
            />
          ) : null}
        </div>

        {canCollapse ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            aria-expanded={isExpanded}
            onClick={() => setIsExpanded((current) => !current)}
            className="w-fit"
          >
            <ChevronDownIcon
              className={cn("size-4 transition-transform duration-200", isExpanded && "rotate-180")}
              aria-hidden="true"
            />
            <span className="font-display text-base tracking-wide uppercase">
              {isExpanded ? "Collapse" : "Expand full text"}
            </span>
          </Button>
        ) : null}
      </div>
    </GlassPanel>
  )
})
