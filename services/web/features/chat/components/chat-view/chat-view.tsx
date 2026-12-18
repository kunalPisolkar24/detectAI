"use client"

import { useCallback, useState } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

import { ChatEmptyState } from "../chat-empty-state"
import { MessageList } from "../message-list"
import { MessageInput } from "../message-input"

export function ChatView() {
  const [messages, setMessages] = useState<ChatMessage[]>([])

  const handleSubmit = useCallback((submission: MessageSubmission) => {
    setMessages((current) => [
      ...current,
      { id: crypto.randomUUID(), role: "user", content: submission.text },
    ])
  }, [])

  return (
    <main className="flex min-h-0 flex-1 flex-col">
      {messages.length === 0 ? (
        <ChatEmptyState />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col">
          <MessageList messages={messages} />
        </div>
      )}
      <div className="mx-auto w-full max-w-3xl shrink-0 px-4 pb-4 sm:px-6 sm:pb-6">
        <MessageInput onSubmit={handleSubmit} />
      </div>
    </main>
  )
}
