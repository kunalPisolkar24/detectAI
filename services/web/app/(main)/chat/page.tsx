import type { Metadata } from "next"

import { ChatEmptyState } from "@/features/chat/components/chat-empty-state"
import { MessageInput } from "@/features/chat/components/message-input"

export const metadata: Metadata = {
  title: "Chat | Detect AI",
  description: "Analyze text with Spark and Flare models",
}

export default function ChatPage() {
  return (
    <main className="flex min-h-0 flex-1 flex-col">
      <ChatEmptyState />
      <div className="mx-auto w-full max-w-3xl px-4 pb-6 sm:px-6">
        <MessageInput />
      </div>
    </main>
  )
}
