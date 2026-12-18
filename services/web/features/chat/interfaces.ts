import type { ChatModel, MessageRole } from "@/features/chat/types"

export interface ChatMessage {
  id: string
  role: MessageRole
  content: string
}

export interface MessageSubmission {
  text: string
  model: ChatModel
}
