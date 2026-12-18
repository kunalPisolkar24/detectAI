"use client"

import Link from "next/link"

import { Button } from "@/components/ui/button"
import { useChatSession } from "@/features/chat/hooks/use-chat-session"

import { ChatEmptyState } from "../chat-empty-state"
import { MessageList } from "../message-list"
import { MessageInput } from "../message-input"

type ChatViewProps = {
  chatId?: string
}

function getLoadErrorMessage(error: Error): string {
  const code = (error as { code?: unknown }).code
  return typeof code === "string" && code ? code : error.message
}

export function ChatView({ chatId }: ChatViewProps) {
  const {
    messages,
    isPending,
    loadError,
    hasOlder,
    isLoadingOlder,
    loadOlder,
    isAnalyzing,
    submit,
    cancelAnalysis,
    retry,
  } = useChatSession({ chatId })

  return (
    <main className="flex min-h-0 flex-1 flex-col">
      {chatId && isPending ? (
        <div className="flex min-h-0 flex-1 items-center justify-center" role="status">
          <p className="text-sm text-muted-foreground">Loading conversation…</p>
        </div>
      ) : chatId && loadError ? (
        <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-4 px-4">
          <p role="alert" className="text-sm text-destructive">
            {getLoadErrorMessage(loadError)}
          </p>
          <Button type="button" variant="glass" size="sm" asChild>
            <Link href="/chat">Start a new chat</Link>
          </Button>
        </div>
      ) : messages.length === 0 ? (
        <ChatEmptyState />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col">
          <MessageList
            messages={messages}
            onRetry={retry}
            isAnalyzing={isAnalyzing}
            hasOlder={hasOlder}
            isLoadingOlder={isLoadingOlder}
            onLoadOlder={loadOlder}
          />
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
