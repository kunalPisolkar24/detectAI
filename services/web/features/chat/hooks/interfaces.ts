import type { ChangeEvent, Dispatch, KeyboardEvent, RefObject, SetStateAction } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"
import type { ChatActionKind } from "@/features/chat/hooks/types"
import type { AnalysisStreamEvent, StreamAnalysisInput } from "@/features/chat/services/types"
import type { ChatSummary } from "@/lib/users/types"

export interface UseMessageInputOptions {
  onSubmit?: (submission: MessageSubmission) => void
  isAnalyzing?: boolean
}

export interface UseAnalysisStreamReturn {
  isRunning: boolean
  run: (
    submission: StreamAnalysisInput,
    onEvent: (event: AnalysisStreamEvent) => void
  ) => Promise<boolean>
  cancel: () => void
}

export interface UseChatSessionOptions {
  chatId?: string
}

export interface UseLocalMessagesReturn {
  messages: ChatMessage[]
  messagesRef: RefObject<ChatMessage[]>
  appendMessages: (newMessages: ChatMessage[]) => void
  updateMessage: (messageId: string, update: (message: ChatMessage) => ChatMessage) => void
  reset: () => void
}

export interface UseAcceptedChatIdReturn {
  acceptedChatId?: string
  acceptedChatIdRef: RefObject<string | undefined>
  effectiveChatId?: string
  accept: (chatId: string) => void
  reset: () => void
}

export interface UseChatHistoryCacheReturn {
  appendMessages: (chatId: string, newMessages: ChatMessage[]) => void
  updateMessage: (
    chatId: string,
    messageId: string,
    update: (message: ChatMessage) => ChatMessage,
  ) => void
  seedChat: (chatId: string, messages: ChatMessage[]) => void
}

export interface UseChatListReturn {
  chats: ChatSummary[]
  isPending: boolean
  loadError: Error | null
  hasOlder: boolean
  isLoadingOlder: boolean
  isLoadingOlderError: boolean
  loadOlder: () => void
  refetchChats: () => void
  isRefetchingChats: boolean
}

export interface RenameChatInput {
  chatId: string
  title: string
}

export interface UseRenameChatReturn {
  renameChat: (input: RenameChatInput) => Promise<ChatSummary>
  isPending: boolean
  errorMessage: string | null
  reset: () => void
}

export interface UseDeleteChatReturn {
  deleteChat: (chatId: string) => Promise<void>
  isPending: boolean
  errorMessage: string | null
  reset: () => void
}

export interface ChatActionTarget {
  chat: ChatSummary
  kind: ChatActionKind
}

export interface UseChatActionsOptions {
  onNavigate?: () => void
}

export interface UseChatActionsReturn {
  actionTarget: ChatActionTarget | null
  openRename: (chat: ChatSummary) => void
  openDelete: (chat: ChatSummary) => void
  closeDialogs: () => void
  submitRename: (title: string) => void
  confirmDelete: () => void
  renamePending: boolean
  renameErrorMessage: string | null
  deletePending: boolean
  deleteErrorMessage: string | null
}

export interface UseChatHistoryReturn {
  messages: ChatMessage[]
  isPending: boolean
  loadError: Error | null
  hasOlder: boolean
  isLoadingOlder: boolean
  loadOlder: () => void
}

export interface UseChatSessionReturn {
  messages: ChatMessage[]
  chatId?: string
  isPending: boolean
  loadError: Error | null
  hasOlder: boolean
  isLoadingOlder: boolean
  loadOlder: () => void
  isAnalyzing: boolean
  submit: (submission: MessageSubmission) => void
  cancelAnalysis: () => void
  retry: (messageId: string) => void
}

export interface UseMessageInputReturn {
  value: string
  canSubmit: boolean
  canUseFlare: boolean
  isFlareSelected: boolean
  toggleFlare: () => void
  textareaRef: RefObject<HTMLTextAreaElement | null>
  fileInputRef: RefObject<HTMLInputElement | null>
  isExtracting: boolean
  extractionError: string | null
  openFilePicker: () => void
  handleFileChange: (event: ChangeEvent<HTMLInputElement>) => void
  handleChange: (event: ChangeEvent<HTMLTextAreaElement>) => void
  handleKeyDown: (event: KeyboardEvent<HTMLTextAreaElement>) => void
  handleSubmit: () => void
}

export interface UseDocumentExtractionOptions {
  onTextExtracted: (text: string) => void
}

export interface UseDocumentExtractionReturn {
  fileInputRef: RefObject<HTMLInputElement | null>
  isExtracting: boolean
  error: string | null
  openFilePicker: () => void
  handleFileChange: (event: ChangeEvent<HTMLInputElement>) => void
  clearError: () => void
}

export interface UseLoadOlderSentinelOptions {
  enabled: boolean
  onLoadOlder?: () => void
}

export interface UseOpenNewChatOptions {
  onNavigate?: () => void
}

export interface UseSidebarHistoryOptions {
  collapsed?: boolean
}

export interface UseSidebarHistoryReturn {
  chats: ChatSummary[]
  isPending: boolean
  loadError: Error | null
  isLoadingOlder: boolean
  isLoadingOlderError: boolean
  loadOlder: () => void
  refetchChats: () => void
  isRefetchingChats: boolean
  activeChatId: string | null
  sentinelRef: RefObject<HTMLDivElement | null>
}

export interface UseUserMenuOptions {
  onNavigate?: () => void
}

export interface UseUserMenuReturn {
  userName: string
  userEmail: string
  userImage?: string
  avatarAltName: string
  tooltipLabel: string
  initials: string
  isAuthenticated: boolean
  isDark: boolean
  isMobile: boolean
  drawerOpen: boolean
  setDrawerOpen: Dispatch<SetStateAction<boolean>>
  showUpgrade: boolean
  logoutPending: boolean
  toggleTheme: () => void
  navigate: (path: string) => void
  navigateFromDrawer: (path: string) => void
  signOut: () => void
  signOutFromDrawer: () => void
  selectUpgrade: () => void
  selectUpgradeFromDrawer: () => void
}
