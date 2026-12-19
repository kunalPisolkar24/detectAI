"use client"

import type { InfiniteData } from "@tanstack/react-query"
import { useMutation, useQueryClient } from "@tanstack/react-query"

import { renameChat } from "../services/rename-chat"
import type { ChatListPage } from "../services/types"
import { chatActionErrorMessage } from "../utils/chat-action-error"
import { mapChatListPages } from "../utils/map-chat-list-pages"
import type { UseRenameChatReturn } from "./interfaces"

export function useRenameChat(): UseRenameChatReturn {
  const queryClient = useQueryClient()

  const mutation = useMutation({
    retry: false,
    mutationFn: (input: { chatId: string; title: string }) =>
      renameChat(queryClient, input.chatId, input.title),
    onSuccess: (summary) => {
      queryClient.setQueryData<InfiniteData<ChatListPage>>(["chat-list"], (data) =>
        mapChatListPages(data, (chats) =>
          chats.map((chat) => (chat.id === summary.id ? summary : chat)),
        ),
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
