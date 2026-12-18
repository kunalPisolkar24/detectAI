import type { AnalysisResult, MessageSubmission } from "@/features/chat/interfaces"

export type ExtractDocumentResponse = {
  text: string
  truncated: boolean
}

export type StreamAnalysisInput = MessageSubmission & {
  chatId?: string
  userMessageId: string
  assistantMessageId: string
}

export type AnalysisStreamEvent =
  | { type: "accepted"; chatId: string }
  | { type: "started"; totalChars: number; totalChunks: number }
  | { type: "progress"; processedChunks: number; totalChunks: number }
  | { type: "final"; result: AnalysisResult }
  | { type: "error"; message: string }
