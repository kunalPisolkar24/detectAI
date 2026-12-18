import type { ChatMessage } from "@/features/chat/interfaces"

export type MessageListProps = {
  messages: ChatMessage[]
  onRetry?: (messageId: string) => void
  isAnalyzing?: boolean
  hasOlder?: boolean
  isLoadingOlder?: boolean
  onLoadOlder?: () => void
}

export type MessageItemProps = {
  message: ChatMessage
  sourceText?: string
  onRetry?: () => void
  isRetryDisabled?: boolean
}

export type UserMessageBubbleProps = {
  content: string
}
