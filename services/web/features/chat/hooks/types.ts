import type { ChatMessage } from "@/features/chat/interfaces"
import type { StreamAnalysisInput } from "@/features/chat/services/types"

export type ChatActionKind = "rename" | "delete"

export type UpdateChatMessage = (
  messageId: string,
  update: (message: ChatMessage) => ChatMessage,
) => void

export type RunAnalysisFor = (
  assistantMessageId: string,
  submission: StreamAnalysisInput,
  onAccepted?: (chatId: string) => void,
) => Promise<void>

export type UserMenuPresentation = "dropdown" | "drawer"

export type OpenNewChatHandler = () => void
