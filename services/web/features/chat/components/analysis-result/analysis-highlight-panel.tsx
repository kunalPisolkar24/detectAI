"use client"

import { memo, useMemo, useState } from "react"
import {
  ChevronsLeftRightIcon,
  ChevronsRightLeftIcon,
  HighlighterIcon,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { GlassPanel } from "@/components/ui/glass-panel"
import { IconTile } from "@/components/ui/icon-tile"
import { cn } from "@/lib/utils"

import { formatPercentage } from "../../utils/formatting"
import { buildHighlightedTextSegments } from "../../utils/highlighted-text"
import type { AnalysisHighlightPanelProps } from "./interfaces"

const COLLAPSE_THRESHOLD = 600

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
      <div className="flex flex-col gap-4 px-2 py-4">
        <div className="flex items-center gap-3">
          <IconTile icon={HighlighterIcon} tone="purple" size="sm" bordered />
          <h3 className="text-xl leading-none font-medium tracking-normal">
            Passage Breakdown
          </h3>
        </div>

        <div
          className={cn(
            "relative rounded-xl border border-black/5 bg-muted/50 p-4 dark:border-white/10",
            isCollapsed && "max-h-64 overflow-hidden"
          )}
        >
          <p
            className={cn(
              "font-editorial text-[15px] leading-7 break-words whitespace-pre-wrap text-foreground",
              isCollapsed && "text-fade-bottom"
            )}
          >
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
                    "box-decoration-clone rounded-md border px-1 py-0.5",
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
        </div>

        {canCollapse ? (
          <Button
            type="button"
            variant="glass"
            size="sm"
            aria-expanded={isExpanded}
            onClick={() => setIsExpanded((current) => !current)}
            className="w-fit"
          >
            {isExpanded ? (
              <ChevronsRightLeftIcon className="size-4 rotate-90" aria-hidden="true" />
            ) : (
              <ChevronsLeftRightIcon className="size-4 rotate-90" aria-hidden="true" />
            )}
            {isExpanded ? "Collapse" : "Expand"}
          </Button>
        ) : null}
      </div>
    </GlassPanel>
  )
})
