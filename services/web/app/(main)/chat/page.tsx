import type { Metadata } from "next"

import { ChatEmptyState } from "@/features/chat/components/chat-empty-state"

export const metadata: Metadata = {
  title: "Chat | Detect AI",
  description: "Analyze text with Spark and Flare models",
}

export default function ChatPage() {
  return (
    <main className="flex min-h-0 flex-1 flex-col">
      <ChatEmptyState />
    </main>
  )
}
