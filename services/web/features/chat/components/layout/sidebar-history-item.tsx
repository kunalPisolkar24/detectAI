"use client"

import Link from "next/link"

import type { ChatSummary } from "@/lib/users/types"
import { cn } from "@/lib/utils"

import { SidebarHistoryItemMenu } from "./sidebar-history-item-menu"

type SidebarHistoryItemProps = {
  chat: ChatSummary
  isActive: boolean
  onNavigate?: () => void
  onRenameRequest: (chat: ChatSummary) => void
  onDeleteRequest: (chat: ChatSummary) => void
}

export function SidebarHistoryItem({
  chat,
  isActive,
  onNavigate,
  onRenameRequest,
  onDeleteRequest,
}: SidebarHistoryItemProps) {
  return (
    <div
      className={cn(
        "group flex items-center rounded-md transition-colors hover:bg-sidebar-accent",
        isActive && "bg-sidebar-accent",
      )}
    >
      <Link
        href={`/chat/${chat.id}`}
        onClick={onNavigate}
        aria-current={isActive ? "page" : undefined}
        className={cn(
          "min-w-0 flex-1 truncate px-3 py-1.5 text-sm text-sidebar-foreground/80 transition-colors hover:text-sidebar-accent-foreground",
          isActive && "font-medium text-sidebar-accent-foreground",
        )}
      >
        {chat.title}
      </Link>

      <SidebarHistoryItemMenu
        title={chat.title}
        isActive={isActive}
        onRename={() => onRenameRequest(chat)}
        onDelete={() => onDeleteRequest(chat)}
      />
    </div>
  )
}
