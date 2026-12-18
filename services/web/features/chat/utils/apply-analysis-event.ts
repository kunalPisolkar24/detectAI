import type { ChatMessage } from "@/features/chat/interfaces"
import type { AnalysisStatus, ChatModel } from "@/features/chat/types"

import type { AnalysisStreamEvent } from "../services/types"

export function createRunningAssistantMessage(
  id: string,
  sourceMessageId: string,
  model: ChatModel
): ChatMessage {
  return {
    id,
    role: "assistant",
    content: "",
    sourceMessageId,
    status: "running",
    progress: { model, processedChunks: 0, totalChunks: 0 },
  }
}

export function applyAnalysisEvent(message: ChatMessage, event: AnalysisStreamEvent): ChatMessage {
  switch (event.type) {
    case "accepted":
      return message
    case "started":
      return {
        ...message,
        status: "running",
        progress: {
          model: message.progress?.model ?? "spark",
          processedChunks: 0,
          totalChunks: event.totalChunks,
          totalChars: event.totalChars,
        },
      }
    case "progress":
      return {
        ...message,
        status: "running",
        progress: {
          model: message.progress?.model ?? "spark",
          processedChunks: event.processedChunks,
          totalChunks: event.totalChunks,
          totalChars: message.progress?.totalChars,
        },
      }
    case "final":
      return {
        ...message,
        status: "completed",
        analysis: event.result,
        progress: undefined,
        error: undefined,
      }
    case "error":
      return failAnalysisMessage(message, "failed", event.message)
  }
}

export function failAnalysisMessage(
  message: ChatMessage,
  status: Extract<AnalysisStatus, "failed" | "cancelled">,
  error?: string
): ChatMessage {
  return { ...message, status, error }
}
