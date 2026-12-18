import { memo } from "react"

import type { MessageItemProps } from "./interfaces"
import { UserMessageBubble } from "./user-message-bubble"

export const MessageItem = memo(function MessageItem({ message }: MessageItemProps) {
  if (message.role !== "user") return null

  return <UserMessageBubble content={message.content} />
})
