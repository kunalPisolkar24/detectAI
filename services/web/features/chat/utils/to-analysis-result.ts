import type { InferenceDetectionResult } from "@/lib/users/types"

import type { AnalysisResult } from "../interfaces"
import { clampScore } from "./formatting"

function fromPercentage(value: number | undefined): number {
  return clampScore((value ?? 0) / 100)
}

export function toAnalysisResult(result: InferenceDetectionResult): AnalysisResult {
  const ai = fromPercentage(result.aiConfidence)
  const human = fromPercentage(result.humanConfidence)
  const label = result.isAiGenerated ? "AI" : "Human"

  return {
    model: result.modelId === "flare" ? "flare" : "spark",
    label,
    confidence: fromPercentage(result.confidenceScore),
    scores: { ai, human },
    highlights: (result.highlightSpans ?? []).map((span) => {
      const aiConfidence = fromPercentage(span.aiConfidence)
      return {
        charStart: span.charStart ?? 0,
        charEnd: span.charEnd ?? 0,
        aiConfidence,
        label: aiConfidence >= 0.5 ? "AI" : "Human",
      }
    }),
  }
}
