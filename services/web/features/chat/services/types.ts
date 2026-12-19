import type {
  AnalysisResult,
  ChatMessage,
  MessageSubmission,
} from "@/features/chat/interfaces"
import type { AnalysisErrorKind } from "@/features/chat/types"
import type { ChatSummary } from "@/lib/users/types"

export type ExtractDocumentResponse = {
  text: string
  truncated: boolean
}

export type ChatHistoryPage = {
  messages: ChatMessage[]
  nextCursor?: string
}

export type ChatListPage = {
  chats: ChatSummary[]
  nextCursor?: string
}

export type StreamAnalysisInput = MessageSubmission & {
  chatId?: string
  userMessageId: string
  assistantMessageId: string
}

export type AnalysisStreamEvent =
  | { type: "accepted"; chatId: string; userMessageId: string }
  | { type: "started"; totalChars: number; totalChunks: number }
  | { type: "progress"; processedChunks: number; totalChunks: number }
  | { type: "final"; result: AnalysisResult }
  | { type: "error"; message: string; kind?: AnalysisErrorKind }
