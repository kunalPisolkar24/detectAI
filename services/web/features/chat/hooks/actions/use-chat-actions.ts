"use client"

import { useCallback, useState } from "react"

import { usePathname, useRouter } from "next/navigation"

import { CHAT_ROUTE } from "@/features/chat/constants"
import type {
  ChatActionTarget,
  UseChatActionsOptions,
  UseChatActionsReturn,
} from "@/features/chat/hooks/interfaces"
import { isActiveChatRoute } from "@/features/chat/utils/chat-route"
import type { ChatSummary } from "@/lib/users/types"
import { useDeleteChat } from "./use-delete-chat"
import { useRenameChat } from "./use-rename-chat"

export function useChatActions(
  options?: UseChatActionsOptions,
): UseChatActionsReturn {
  const pathname = usePathname()
  const router = useRouter()
  const rename = useRenameChat()
  const deletion = useDeleteChat()
  const [actionTarget, setActionTarget] = useState<ChatActionTarget | null>(null)

  const closeDialogs = useCallback(() => {
    setActionTarget(null)
    rename.reset()
    deletion.reset()
  }, [rename, deletion])

  const openRename = useCallback((chat: ChatSummary) => {
    setActionTarget({ chat, kind: "rename" })
  }, [])

  const openDelete = useCallback((chat: ChatSummary) => {
    setActionTarget({ chat, kind: "delete" })
  }, [])

  const submitRename = useCallback(
    (title: string) => {
      if (actionTarget?.kind !== "rename") return

      void (async () => {
        try {
          await rename.renameChat({ chatId: actionTarget.chat.id, title })
          closeDialogs()
        } catch {
          // The leaf hook owns the error message; the dialog stays open to show it.
        }
      })()
    },
    [actionTarget, rename, closeDialogs],
  )

  const confirmDelete = useCallback(() => {
    if (actionTarget?.kind !== "delete") return

    const chatId = actionTarget.chat.id
    const wasActive = isActiveChatRoute(pathname, chatId)

    void (async () => {
      try {
        await deletion.deleteChat(chatId)
      } catch {
        return
      }

      closeDialogs()
      if (wasActive) {
        options?.onNavigate?.()
        router.replace(CHAT_ROUTE)
      }
    })()
  }, [actionTarget, deletion, closeDialogs, options, pathname, router])

  return {
    actionTarget,
    openRename,
    openDelete,
    closeDialogs,
    submitRename,
    confirmDelete,
    renamePending: rename.isPending,
    renameErrorMessage: rename.errorMessage,
    deletePending: deletion.isPending,
    deleteErrorMessage: deletion.errorMessage,
  }
}
