"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"

import { listChats } from "../services/list-chats"
import type { UseChatListReturn } from "./interfaces"

export function useChatList(): UseChatListReturn {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ["chat-list"],
    queryFn: () => listChats(queryClient),
    staleTime: Infinity,
  })

  return {
    chats: query.data ?? [],
    isPending: query.isPending,
    loadError: query.error,
  }
}
