"use client"

import { useMemo } from "react"

import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller"

import type { MessageListProps } from "./interfaces"
import { MessageItem } from "./message-item"

const SCROLL_PREVIOUS_ITEM_PEEK = 64

export function MessageList({ messages, onRetry, isAnalyzing = false }: MessageListProps) {
  const contentById = useMemo(
    () => new Map(messages.map((message) => [message.id, message.content])),
    [messages]
  )
  return (
    <MessageScrollerProvider
      autoScroll
      defaultScrollPosition="last-anchor"
      scrollPreviousItemPeek={SCROLL_PREVIOUS_ITEM_PEEK}
    >
      <MessageScroller>
        <MessageScrollerViewport>
          <MessageScrollerContent className="mx-4 mt-4 mb-4 max-w-3xl sm:mx-6 sm:mt-6 sm:mb-6 lg:mx-auto">
            {messages.map((message) => (
              <MessageScrollerItem
                key={message.id}
                messageId={message.id}
                scrollAnchor={message.role === "user"}
              >
                <MessageItem
                  message={message}
                  sourceText={
                    message.sourceMessageId
                      ? contentById.get(message.sourceMessageId)
                      : undefined
                  }
                  onRetry={
                    onRetry &&
                    (message.status === "failed" || message.status === "cancelled")
                      ? () => onRetry(message.id)
                      : undefined
                  }
                  isRetryDisabled={isAnalyzing}
                />
              </MessageScrollerItem>
            ))}
          </MessageScrollerContent>
        </MessageScrollerViewport>
        <MessageScrollerButton />
      </MessageScroller>
    </MessageScrollerProvider>
  )
}
