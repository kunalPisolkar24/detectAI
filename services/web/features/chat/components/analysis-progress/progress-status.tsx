import { memo } from "react"

import type { ProgressStatusProps } from "./interfaces"

function getStatusText(processedChunks: number, totalChunks: number): string {
  if (totalChunks === 0) return "Starting analysis…"
  if (processedChunks === 0) return `Preparing ${totalChunks} chunks…`
  if (processedChunks < totalChunks) {
    return `Analyzing chunk ${processedChunks} of ${totalChunks}…`
  }
  return "Finalizing analysis…"
}

export const ProgressStatus = memo(function ProgressStatus({ progress }: ProgressStatusProps) {
  return (
    <p className="text-sm text-muted-foreground">
      {getStatusText(progress.processedChunks, progress.totalChunks)}
    </p>
  )
})
