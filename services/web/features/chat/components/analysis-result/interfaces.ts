import type {
  AnalysisHighlightSpan,
  AnalysisResult,
  AnalysisScore,
} from "@/features/chat/interfaces"
import type { AnalysisLabel } from "@/features/chat/types"

export type AnalysisResultViewProps = {
  result: AnalysisResult
  sourceText: string
}

export type AnalysisCardProps = {
  result: AnalysisResult
}

export type VerdictChipProps = {
  label: AnalysisLabel
}

export type ScoreMeterProps = {
  scores: AnalysisScore
}

export type AnalysisHighlightPanelProps = {
  sourceText: string
  highlights: AnalysisHighlightSpan[]
}
