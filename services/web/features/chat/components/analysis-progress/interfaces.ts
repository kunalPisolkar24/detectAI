import type { StreamingAnalysisProgress } from "@/features/chat/interfaces"
import type { AnalysisStatus, ChatModel } from "@/features/chat/types"

export type AnalysisProgressCardProps = {
  progress: StreamingAnalysisProgress
}

export type ProgressHeaderProps = {
  model: ChatModel
}

export type ProgressMeterProps = {
  processedChunks: number
  totalChunks: number
}

export type ProgressStatusProps = {
  progress: StreamingAnalysisProgress
}

export type AnalysisErrorCardProps = {
  status: Extract<AnalysisStatus, "failed" | "cancelled">
  error?: string
  onRetry?: () => void
  isRetryDisabled?: boolean
}
