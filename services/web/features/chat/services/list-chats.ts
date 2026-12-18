import type { QueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import type { ChatSummary } from "@/lib/users/types"

type ListChatsResponse = {
  chats: ChatSummary[]
}

export async function listChats(queryClient: QueryClient): Promise<ChatSummary[]> {
  const response = await fetchAuthedJson<ListChatsResponse>("/api/chat", queryClient)
  return response.chats
}
