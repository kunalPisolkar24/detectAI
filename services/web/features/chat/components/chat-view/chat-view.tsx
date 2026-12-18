"use client"

import { useChatSession } from "@/features/chat/hooks/use-chat-session"

import { ChatEmptyState } from "../chat-empty-state"
import { MessageList } from "../message-list"
import { MessageInput } from "../message-input"

export function ChatView() {
  const { messages, isAnalyzing, submit, cancelAnalysis, retry } = useChatSession()

  return (
    <main className="flex min-h-0 flex-1 flex-col">
      {messages.length === 0 ? (
        <ChatEmptyState />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col">
          <MessageList messages={messages} onRetry={retry} isAnalyzing={isAnalyzing} />
        </div>
      )}
      <div className="shrink-0">
        <div className="ml-4 mr-2 max-w-3xl pb-4 sm:ml-6 sm:mr-4 sm:pb-6 lg:mx-auto lg:max-w-204">
          <MessageInput onSubmit={submit} isAnalyzing={isAnalyzing} onCancel={cancelAnalysis} />
        </div>
      </div>
    </main>
  )
}
