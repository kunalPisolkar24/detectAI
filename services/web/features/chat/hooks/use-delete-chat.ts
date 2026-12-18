"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"

import type { ChatSummary } from "@/lib/users/types"

import { deleteChat } from "../services/delete-chat"
import { chatActionErrorMessage } from "../utils/chat-action-error"
import type { UseDeleteChatReturn } from "./interfaces"

export function useDeleteChat(): UseDeleteChatReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (chatId: string) => deleteChat(queryClient, chatId),
    onSuccess: (_data, chatId) => {
      queryClient.setQueryData<ChatSummary[]>(["chat-list"], (chats) =>
        chats?.filter((chat) => chat.id !== chatId),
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
