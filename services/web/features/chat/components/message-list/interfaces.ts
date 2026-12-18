import type { ChatMessage } from "@/features/chat/interfaces"

export type MessageListProps = {
  messages: ChatMessage[]
}

export type MessageItemProps = {
  message: ChatMessage
  sourceText?: string
}

export type UserMessageBubbleProps = {
  content: string
}
