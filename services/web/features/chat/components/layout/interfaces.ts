import type { ButtonHTMLAttributes, ReactNode, Ref, RefObject } from "react"

import type { UseChatActionsReturn, UseUserMenuReturn } from "@/features/chat/hooks/interfaces"
import type { UserMenuPresentation } from "@/features/chat/hooks/types"
import type { ChatSummary } from "@/lib/users/types"

export interface SidebarHeaderProps {
  collapsed?: boolean
  onToggle?: () => void
}

export interface SidebarActionsProps {
  collapsed?: boolean
  onNewChat: () => void
}

export interface SidebarCollapseToggleProps {
  collapsed: boolean
  onToggle: () => void
}

export interface SidebarFooterProps {
  collapsed?: boolean
  onNavigate?: () => void
}

export interface SidebarHistoryProps {
  collapsed?: boolean
  onNavigate?: () => void
  onRenameRequest: (chat: ChatSummary) => void
  onDeleteRequest: (chat: ChatSummary) => void
}

export interface SidebarHistoryListProps {
  chats: ChatSummary[]
  activeChatId: string | null
  sentinelRef: RefObject<HTMLDivElement | null>
  isLoadingOlder: boolean
  isLoadingOlderError: boolean
  onLoadOlder: () => void
  onNavigate?: () => void
  onRenameRequest: (chat: ChatSummary) => void
  onDeleteRequest: (chat: ChatSummary) => void
}

export interface SidebarHistoryItemProps {
  chat: ChatSummary
  isActive: boolean
  onNavigate?: () => void
  onRenameRequest: (chat: ChatSummary) => void
  onDeleteRequest: (chat: ChatSummary) => void
}

export interface SidebarHistoryItemMenuProps {
  title: string
  isActive: boolean
  onRename: () => void
  onDelete: () => void
}

export interface UserMenuProps {
  collapsed?: boolean
  onNavigate?: () => void
}

export interface UserMenuTriggerProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  collapsed: boolean
  isAuthenticated: boolean
  userName: string
  userEmail: string
  userImage?: string
  avatarAltName: string
  initials: string
  ref?: Ref<HTMLButtonElement>
}

export interface UserMenuIdentityProps {
  userName: string
  userEmail: string
}

export interface UpgradePlanMenuItemProps {
  presentation: UserMenuPresentation
  visible: boolean
  onSelect: () => void
}

export interface DrawerMenuRowProps {
  disabled?: boolean
  onClick: () => void
  children: ReactNode
}

export interface UserMenuDrawerProps {
  menu: UseUserMenuReturn
}

export interface UserMenuDropdownProps {
  menu: UseUserMenuReturn
  collapsed: boolean
}

export interface ChatActionDialogsProps {
  actions: UseChatActionsReturn
}

export interface RenameChatDialogProps {
  chat: ChatSummary
  isPending: boolean
  errorMessage: string | null
  onClose: () => void
  onSubmit: (title: string) => void
}

export interface DeleteChatDialogProps {
  chat: ChatSummary
  isPending: boolean
  errorMessage: string | null
  onClose: () => void
  onConfirm: () => void
}

export interface DialogErrorProps {
  message: string | null
  isMobile: boolean
}
