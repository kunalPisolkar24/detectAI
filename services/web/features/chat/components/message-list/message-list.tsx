"use client"

import { useMemo } from "react"

import { Loader2 } from "lucide-react"

import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@/components/ui/message-scroller"
import { useLoadOlderSentinel } from "@/features/chat/hooks/use-load-older-sentinel"

import type { MessageListProps } from "./interfaces"
import { MessageItem } from "./message-item"

const SCROLL_PREVIOUS_ITEM_PEEK = 64

export function MessageList({
  messages,
  onRetry,
  isAnalyzing = false,
  hasOlder = false,
  isLoadingOlder = false,
  onLoadOlder,
}: MessageListProps) {
  const sentinelRef = useLoadOlderSentinel({
    enabled: hasOlder && !isLoadingOlder,
    onLoadOlder,
  })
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
            <div ref={sentinelRef} aria-hidden="true" className="h-1 shrink-0" />
            {isLoadingOlder && (
              <div
                role="status"
                className="flex items-center justify-center gap-2 py-2 text-sm text-muted-foreground"
              >
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                Loading older messages…
              </div>
            )}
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
