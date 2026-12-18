import type { AnalysisResult } from "@/features/chat/interfaces"

export type ExtractDocumentResponse = {
  text: string
  truncated: boolean
}

export type AnalysisStreamEvent =
  | { type: "started"; totalChars: number; totalChunks: number }
  | { type: "progress"; processedChunks: number; totalChunks: number }
  | { type: "final"; result: AnalysisResult }
  | { type: "error"; message: string }
