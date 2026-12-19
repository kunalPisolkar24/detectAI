import type { StreamingAnalysisProgress } from "@/features/chat/interfaces"
import type { AnalysisErrorKind, AnalysisStatus, ChatModel } from "@/features/chat/types"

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
  errorKind?: AnalysisErrorKind
  onRetry?: () => void
  isRetryDisabled?: boolean
}
