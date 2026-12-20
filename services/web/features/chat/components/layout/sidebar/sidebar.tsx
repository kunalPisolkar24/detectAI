"use client"

import { useEffect } from "react"

import { m } from "framer-motion"

import { useChatActions } from "@/features/chat/hooks/actions/use-chat-actions"
import { useOpenNewChat } from "@/features/chat/hooks/layout/use-open-new-chat"
import { useSidebarStore } from "@/features/chat/stores/sidebar-store"

import { SIDEBAR_COLLAPSED_WIDTH, SIDEBAR_OPEN_WIDTH } from "../constants"
import { ChatActionDialogs } from "../chat-action-dialogs"
import { SidebarActions } from "./sidebar-actions"
import { SidebarCollapseToggle } from "./sidebar-collapse-toggle"
import { SidebarFooter } from "./sidebar-footer"
import { SidebarHeader } from "./sidebar-header"
import { SidebarHistory } from "./sidebar-history"

export function Sidebar() {
  const isOpen = useSidebarStore((state) => state.isOpen)
  const toggle = useSidebarStore((state) => state.toggle)
  const chatActions = useChatActions()
  const openNewChat = useOpenNewChat()

  useEffect(() => {
    void useSidebarStore.persist.rehydrate()
  }, [])

  return (
    <>
      <m.aside
        initial={false}
        animate={{ width: isOpen ? SIDEBAR_OPEN_WIDTH : SIDEBAR_COLLAPSED_WIDTH }}
        transition={{ type: "spring", stiffness: 300, damping: 30 }}
        className="relative z-30 hidden h-full min-h-0 shrink-0 flex-col overflow-hidden border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex"
      >
        <SidebarHeader collapsed={!isOpen} onToggle={toggle} />

        <div className="px-3 py-2">
          <SidebarActions collapsed={!isOpen} onNewChat={openNewChat} />
        </div>

        {!isOpen ? (
          <div className="flex justify-center px-3 pb-2">
            <SidebarCollapseToggle collapsed onToggle={toggle} />
          </div>
        ) : null}

        <SidebarHistory
          collapsed={!isOpen}
          onRenameRequest={chatActions.openRename}
          onDeleteRequest={chatActions.openDelete}
        />
        <SidebarFooter collapsed={!isOpen} />
      </m.aside>

      <ChatActionDialogs actions={chatActions} />
    </>
  )
}
