"use client"

import { useMutation, useQueryClient } from "@tanstack/react-query"

import type { ChatSummary } from "@/lib/users/types"

import { renameChat } from "../services/rename-chat"
import { chatActionErrorMessage } from "../utils/chat-action-error"
import type { UseRenameChatReturn } from "./interfaces"

export function useRenameChat(): UseRenameChatReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (input: { chatId: string; title: string }) =>
      renameChat(queryClient, input.chatId, input.title),
    onSuccess: (summary) => {
      queryClient.setQueryData<ChatSummary[]>(["chat-list"], (chats) =>
        chats?.map((chat) => (chat.id === summary.id ? summary : chat)),
      )
    },
  })

  return {
    renameChat: mutation.mutateAsync,
    isPending: mutation.isPending,
    errorMessage: mutation.error
      ? chatActionErrorMessage(
          mutation.error,
          "Unable to rename this chat. Please try again.",
        )
      : null,
    reset: mutation.reset,
  }
}
