"use client"

import { useState } from "react"

import { usePathname, useRouter } from "next/navigation"

import { useChatList } from "@/features/chat/hooks/use-chat-list"
import { useDeleteChat } from "@/features/chat/hooks/use-delete-chat"
import { useRenameChat } from "@/features/chat/hooks/use-rename-chat"
import type { ChatSummary } from "@/lib/users/types"

import { DeleteChatDialog } from "./delete-chat-dialog"
import { RenameChatDialog } from "./rename-chat-dialog"
import { SidebarHistoryItem } from "./sidebar-history-item"

type SidebarHistoryProps = {
  collapsed?: boolean
  onNavigate?: () => void
}

type ChatActionTarget = {
  chat: ChatSummary
  kind: "rename" | "delete"
}

export function SidebarHistory({ collapsed = false, onNavigate }: SidebarHistoryProps) {
  const pathname = usePathname()
  const router = useRouter()
  const { chats, isPending, loadError } = useChatList()
  const rename = useRenameChat()
  const deletion = useDeleteChat()
  const [actionTarget, setActionTarget] = useState<ChatActionTarget | null>(null)

  function closeDialog() {
    setActionTarget(null)
    rename.reset()
    deletion.reset()
  }

  async function handleRenameSubmit(title: string) {
    if (actionTarget?.kind !== "rename") return

    try {
      await rename.renameChat({ chatId: actionTarget.chat.id, title })
      closeDialog()
    } catch {
      // The leaf hook owns the error message; the dialog stays open to show it.
    }
  }

  async function handleDeleteConfirm() {
    if (actionTarget?.kind !== "delete") return

    const chatId = actionTarget.chat.id
    const wasActive = pathname === `/chat/${chatId}`

    try {
      await deletion.deleteChat(chatId)
    } catch {
      return
    }

    closeDialog()
    if (wasActive) {
      onNavigate?.()
      router.replace("/chat")
    }
  }

  if (collapsed) {
    return (
      <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden py-2">
        <div className="flex justify-center pt-2">
          <span className="h-px w-8 bg-border/60" />
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-0 flex-1 overflow-y-auto overflow-x-hidden py-2">
      <p className="px-4 py-1 text-[11px] font-bold uppercase tracking-widest text-muted-foreground">
        Recent Chats
      </p>
      <nav aria-label="Recent chats" className="px-2 pt-1">
        {isPending ? (
          <p className="px-3 py-1.5 text-sm text-muted-foreground">Loading chats…</p>
        ) : loadError ? (
          <p role="alert" className="px-3 py-1.5 text-sm text-muted-foreground">
            Couldn’t load chats.
          </p>
        ) : chats.length === 0 ? (
          <p className="px-3 py-1.5 text-sm text-muted-foreground">No chats yet</p>
        ) : (
          <ul className="flex flex-col gap-0.5">
            {chats.map((chat) => (
              <li key={chat.id}>
                <SidebarHistoryItem
                  chat={chat}
                  isActive={pathname === `/chat/${chat.id}`}
                  onNavigate={onNavigate}
                  onRenameRequest={(target) =>
                    setActionTarget({ chat: target, kind: "rename" })
                  }
                  onDeleteRequest={(target) =>
                    setActionTarget({ chat: target, kind: "delete" })
                  }
                />
              </li>
            ))}
          </ul>
        )}
      </nav>

      {actionTarget?.kind === "rename" ? (
        <RenameChatDialog
          key={actionTarget.chat.id}
          chat={actionTarget.chat}
          isPending={rename.isPending}
          errorMessage={rename.errorMessage}
          onClose={closeDialog}
          onSubmit={(title) => void handleRenameSubmit(title)}
        />
      ) : null}

      {actionTarget?.kind === "delete" ? (
        <DeleteChatDialog
          key={actionTarget.chat.id}
          chat={actionTarget.chat}
          isPending={deletion.isPending}
          errorMessage={deletion.errorMessage}
          onClose={closeDialog}
          onConfirm={() => void handleDeleteConfirm()}
        />
      ) : null}
    </div>
  )
}
