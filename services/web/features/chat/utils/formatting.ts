import type { AnalysisLabel, ChatModel } from "@/features/chat/types"

export function clampScore(value: number): number {
  return Math.min(1, Math.max(0, value))
}

export function formatPercentage(value: number): string {
  return `${Math.round(clampScore(value) * 100)}%`
}

export function getModelDisplayName(model: ChatModel): string {
  return model === "spark" ? "Spark" : "Flare"
}

const VERDICT_CONFIG = {
  AI: {
    dotClassName: "bg-purple-500",
    textClassName: "text-purple-600 dark:text-purple-300",
  },
  Human: {
    dotClassName: "bg-emerald-500",
    textClassName: "text-emerald-600 dark:text-emerald-300",
  },
} as const

export function getAnalysisVerdictConfig(label: AnalysisLabel) {
  return VERDICT_CONFIG[label]
}
