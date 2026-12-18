"use client"

import { usePathname } from "next/navigation"

import { useChatList } from "@/features/chat/hooks/use-chat-list"

import { SidebarHistoryItem } from "./sidebar-history-item"

type SidebarHistoryProps = {
  collapsed?: boolean
  onNavigate?: () => void
}

export function SidebarHistory({ collapsed = false, onNavigate }: SidebarHistoryProps) {
  const pathname = usePathname()
  const { chats, isPending, loadError } = useChatList()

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
                  id={chat.id}
                  title={chat.title}
                  isActive={pathname === `/chat/${chat.id}`}
                  onNavigate={onNavigate}
                />
              </li>
            ))}
          </ul>
        )}
      </nav>
    </div>
  )
}
