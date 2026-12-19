"use client"

import type { InfiniteData } from "@tanstack/react-query"
import { useMutation, useQueryClient } from "@tanstack/react-query"

import { deleteChat } from "../services/delete-chat"
import type { ChatListPage } from "../services/types"
import { chatActionErrorMessage } from "../utils/chat-action-error"
import { mapChatListPages } from "../utils/map-chat-list-pages"
import type { UseDeleteChatReturn } from "./interfaces"

export function useDeleteChat(): UseDeleteChatReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (chatId: string) => deleteChat(queryClient, chatId),
    onSuccess: (_data, chatId) => {
      queryClient.setQueryData<InfiniteData<ChatListPage>>(["chat-list"], (data) =>
        mapChatListPages(data, (chats) => chats.filter((chat) => chat.id !== chatId)),
      )
      queryClient.removeQueries({ queryKey: ["chat", chatId] })
    },
  })

  return {
    deleteChat: mutation.mutateAsync,
    isPending: mutation.isPending,
    errorMessage: mutation.error
      ? chatActionErrorMessage(
          mutation.error,
          "Unable to delete this chat. Please try again.",
        )
      : null,
    reset: mutation.reset,
  }
}
