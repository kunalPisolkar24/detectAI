"use client"

import { useCallback, useState } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

import { buildMockAnalysis } from "../../utils/mock-analysis"
import { ChatEmptyState } from "../chat-empty-state"
import { MessageList } from "../message-list"
import { MessageInput } from "../message-input"

export function ChatView() {
  const [messages, setMessages] = useState<ChatMessage[]>([])

  // Preview fixture: the real analysis arrives with the data-wiring piece.
  const handleSubmit = useCallback((submission: MessageSubmission) => {
    const userMessageId = crypto.randomUUID()

    setMessages((current) => [
      ...current,
      { id: userMessageId, role: "user", content: submission.text },
      {
        id: crypto.randomUUID(),
        role: "assistant",
        content: "",
        analysis: buildMockAnalysis(submission.text, submission.model),
        sourceMessageId: userMessageId,
      },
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
      <div className="shrink-0">
        <div className="ml-4 mr-2 max-w-3xl pb-4 sm:ml-6 sm:mr-4 sm:pb-6 lg:mx-auto lg:max-w-204">
          <MessageInput onSubmit={handleSubmit} />
        </div>
      </div>
    </main>
  )
}
