"use client"

import { usePathname } from "next/navigation"
import { Loader2 } from "lucide-react"

import { ErrorPill } from "@/components/ui/error-pill"
import { Skeleton } from "@/components/ui/skeleton"
import { useChatList } from "@/features/chat/hooks/use-chat-list"
import { useLoadOlderSentinel } from "@/features/chat/hooks/use-load-older-sentinel"
import type { ChatSummary } from "@/lib/users/types"

import { SidebarHistoryItem } from "./sidebar-history-item"

type SidebarHistoryProps = {
  collapsed?: boolean
  onNavigate?: () => void
  onRenameRequest: (chat: ChatSummary) => void
  onDeleteRequest: (chat: ChatSummary) => void
}

function SidebarHistorySkeleton() {
  return (
    <>
      <p role="status" className="sr-only">
        Loading chats...
      </p>
      <ul aria-hidden="true" className="flex flex-col gap-0.5">
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-40 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-28 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-36 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-24 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-44 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-32 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-40 max-w-full" />
        </li>
        <li className="flex h-8 items-center px-3">
          <Skeleton className="h-4 w-24 max-w-full" />
        </li>
      </ul>
    </>
  )
}

export function SidebarHistory({
  collapsed = false,
  onNavigate,
  onRenameRequest,
  onDeleteRequest,
}: SidebarHistoryProps) {
  const pathname = usePathname()
  const {
    chats,
    isPending,
    loadError,
    hasOlder,
    isLoadingOlder,
    isLoadingOlderError,
    loadOlder,
    refetchChats,
    isRefetchingChats,
  } = useChatList()
  const sentinelRef = useLoadOlderSentinel({
    enabled: !collapsed && hasOlder && !isLoadingOlder && !isLoadingOlderError,
    onLoadOlder: loadOlder,
  })

  if (collapsed) {
    return (
      <div className="scrollbar-subtle min-h-0 flex-1 overflow-y-auto overflow-x-hidden py-2">
        <div className="flex justify-center pt-2">
          <span className="h-px w-8 bg-border/60" />
        </div>
      </div>
    )
  }

  return (
    <div className="scrollbar-subtle min-h-0 flex-1 overflow-y-auto overflow-x-hidden py-2">
      <p className="whitespace-nowrap px-4 py-1 text-[11px] font-bold uppercase tracking-widest text-muted-foreground">
        Recent Chats
      </p>
      <nav aria-label="Recent chats" className="px-2 pt-1">
        {isPending ? (
          <SidebarHistorySkeleton />
        ) : loadError && chats.length === 0 ? (
          <ErrorPill onRetry={refetchChats} isRetrying={isRefetchingChats}>
            Couldn’t load chats.
          </ErrorPill>
        ) : chats.length === 0 ? (
          <p className="px-3 py-1.5 text-sm text-muted-foreground">No chats yet</p>
        ) : (
          <>
            <ul className="flex flex-col gap-0.5">
              {chats.map((chat) => (
                <li key={chat.id}>
                  <SidebarHistoryItem
                    chat={chat}
                    isActive={pathname === `/chat/${chat.id}`}
                    onNavigate={onNavigate}
                    onRenameRequest={onRenameRequest}
                    onDeleteRequest={onDeleteRequest}
                  />
                </li>
              ))}
            </ul>
            <div ref={sentinelRef} aria-hidden="true" className="h-1 shrink-0" />
            {isLoadingOlder && (
              <div
                role="status"
                className="flex items-center justify-center gap-2 py-2 text-sm text-muted-foreground"
              >
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                Loading older chats…
              </div>
            )}
            {isLoadingOlderError && !isLoadingOlder && (
              <ErrorPill className="mt-2" onRetry={loadOlder} isRetrying={isLoadingOlder}>
                Couldn’t load older chats.
              </ErrorPill>
            )}
          </>
        )}
      </nav>
    </div>
  )
}
