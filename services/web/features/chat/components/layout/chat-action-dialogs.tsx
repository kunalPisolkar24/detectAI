"use client"

import type { UseChatActionsReturn } from "@/features/chat/hooks/interfaces"

import { DeleteChatDialog } from "./delete-chat-dialog"
import { RenameChatDialog } from "./rename-chat-dialog"

type ChatActionDialogsProps = {
  actions: UseChatActionsReturn
}

export function ChatActionDialogs({ actions }: ChatActionDialogsProps) {
  const { actionTarget } = actions

  return (
    <>
      {actionTarget?.kind === "rename" ? (
        <RenameChatDialog
          key={actionTarget.chat.id}
          chat={actionTarget.chat}
          isPending={actions.renamePending}
          errorMessage={actions.renameErrorMessage}
          onClose={actions.closeDialogs}
          onSubmit={actions.submitRename}
        />
      ) : null}

      {actionTarget?.kind === "delete" ? (
        <DeleteChatDialog
          key={actionTarget.chat.id}
          chat={actionTarget.chat}
          isPending={actions.deletePending}
          errorMessage={actions.deleteErrorMessage}
          onClose={actions.closeDialogs}
          onConfirm={actions.confirmDelete}
        />
      ) : null}
    </>
  )
}
