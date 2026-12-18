import { memo } from "react"

import { AnalysisResultView } from "../analysis-result"
import type { MessageItemProps } from "./interfaces"
import { UserMessageBubble } from "./user-message-bubble"

export const MessageItem = memo(function MessageItem({
  message,
  sourceText,
}: MessageItemProps) {
  if (message.role === "user") {
    return <UserMessageBubble content={message.content} />
  }

  if (!message.analysis) return null

  return <AnalysisResultView result={message.analysis} sourceText={sourceText ?? ""} />
})
