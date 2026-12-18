import type {
  AnalysisHighlightSpan,
  AnalysisResult,
} from "@/features/chat/interfaces"
import type { AnalysisLabel, ChatModel } from "@/features/chat/types"

const WINDOW_SIZE = 180
const GAP_SIZE = 40

const AI_CONFIDENCES = [0.72, 0.84, 0.91, 0.78]
const HUMAN_CONFIDENCES = [0.12, 0.24, 0.18, 0.29]

const SCORES_BY_MODEL = {
  spark: { ai: 0.38, human: 0.62 },
  flare: { ai: 0.72, human: 0.28 },
} as const

function buildMockHighlights(text: string): AnalysisHighlightSpan[] {
  const highlights: AnalysisHighlightSpan[] = []
  let cursor = 0
  let windowIndex = 0

  while (cursor < text.length) {
    const label: AnalysisLabel = windowIndex % 2 === 0 ? "Human" : "AI"
    const cycleIndex = Math.floor(windowIndex / 2)

    let end = Math.min(text.length, cursor + WINDOW_SIZE)
    if (end < text.length) {
      const lastSpace = text.lastIndexOf(" ", end)
      if (lastSpace > cursor) end = lastSpace
    }

    if (end > cursor) {
      highlights.push({
        charStart: cursor,
        charEnd: end,
        aiConfidence:
          label === "AI"
            ? AI_CONFIDENCES[cycleIndex % AI_CONFIDENCES.length]
            : HUMAN_CONFIDENCES[cycleIndex % HUMAN_CONFIDENCES.length],
        label,
      })
    }

    cursor = end + GAP_SIZE
    windowIndex += 1
  }

  return highlights
}

export function buildMockAnalysis(text: string, model: ChatModel): AnalysisResult {
  const scores = SCORES_BY_MODEL[model]
  const label: AnalysisLabel = scores.ai > scores.human ? "AI" : "Human"

  return {
    model,
    label,
    confidence: Math.max(scores.ai, scores.human),
    scores,
    highlights: buildMockHighlights(text),
  }
}
