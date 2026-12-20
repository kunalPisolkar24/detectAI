import type {
  ChangeEvent,
  Dispatch,
  FormEvent,
  KeyboardEvent,
  RefObject,
  SetStateAction,
} from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"
import type { ChatModel } from "@/features/chat/types"
import type {
  ChatActionKind,
  OpenNewChatHandler,
  RunAnalysisFor,
  UpdateChatMessage,
} from "@/features/chat/hooks/types"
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

export interface UseConversationMessagesReturn {
  messages: ChatMessage[]
  localMessagesRef: RefObject<ChatMessage[]>
  appendMessages: (newMessages: ChatMessage[]) => void
  updateMessage: UpdateChatMessage
  seedChat: (chatId: string, messages: ChatMessage[]) => void
  resetLocalMessages: () => void
  isPending: boolean
  loadError: Error | null
  hasOlder: boolean
  isLoadingOlder: boolean
  loadOlder: () => void
}

export interface UseRunAnalysisOptions {
  run: UseAnalysisStreamReturn["run"]
  updateMessage: UpdateChatMessage
  acceptChatId: (chatId: string) => void
}

export interface UseRunAnalysisReturn {
  runFor: RunAnalysisFor
}

export interface UseSubmitMessageOptions {
  isRunning: boolean
  effectiveChatId?: string
  acceptedChatIdRef: RefObject<string | undefined>
  localMessagesRef: RefObject<ChatMessage[]>
  appendMessages: (newMessages: ChatMessage[]) => void
  seedChat: (chatId: string, messages: ChatMessage[]) => void
  runFor: RunAnalysisFor
}

export interface UseSubmitMessageReturn {
  submit: (submission: MessageSubmission) => void
}

export interface UseRetryMessageOptions {
  isRunning: boolean
  messages: ChatMessage[]
  effectiveChatId?: string
  updateMessage: UpdateChatMessage
  runFor: RunAnalysisFor
}

export interface UseRetryMessageReturn {
  retry: (messageId: string) => void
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

export interface UseConfirmDeleteChatOptions {
  actionTarget: ChatActionTarget | null
  deleteChat: (chatId: string) => Promise<void>
  closeDialogs: () => void
  onNavigate?: () => void
}

export interface UseConfirmDeleteChatReturn {
  confirmDelete: () => void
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

export interface UseChatSidebarActionsOptions {
  onNavigate?: () => void
}

export interface UseChatSidebarActionsReturn {
  chatActions: UseChatActionsReturn
  openNewChat: OpenNewChatHandler
}

export interface UseSidebarReturn {
  isOpen: boolean
  collapsed: boolean
  toggle: () => void
  chatActions: UseChatActionsReturn
  openNewChat: OpenNewChatHandler
}

export interface UseMobileSidebarReturn {
  open: boolean
  setOpen: Dispatch<SetStateAction<boolean>>
  close: () => void
  chatActions: UseChatActionsReturn
  openNewChat: OpenNewChatHandler
  handleRenameRequest: (chat: ChatSummary) => void
}

export interface UseRenameChatDialogOptions {
  chat: ChatSummary
  isPending: boolean
  onClose: () => void
  onSubmit: (title: string) => void
}

export interface UseRenameChatDialogReturn {
  isMobile: boolean
  draftTitle: string
  titleCount: number
  canSubmit: boolean
  handleTitleChange: (event: ChangeEvent<HTMLInputElement>) => void
  handleSubmit: (event: FormEvent<HTMLFormElement>) => void
  handleOpenChange: (open: boolean) => void
}

export interface UseMessageListOptions {
  messages: ChatMessage[]
  onRetry?: (messageId: string) => void
  isAnalyzing?: boolean
  hasOlder?: boolean
  isLoadingOlder?: boolean
  onLoadOlder?: () => void
}

export interface UseMessageListReturn {
  sentinelRef: RefObject<HTMLDivElement | null>
  sourceTextFor: (sourceMessageId?: string) => string | undefined
  retryHandlerFor: (message: ChatMessage) => (() => void) | undefined
}

export interface UseModelSelectionReturn {
  isFlareSelected: boolean
  toggleFlare: () => void
  canUseFlare: boolean
  model: ChatModel
}

export interface UseUserIdentityReturn {
  userName: string
  userEmail: string
  userImage?: string
  avatarAltName: string
  tooltipLabel: string
  initials: string
  isAuthenticated: boolean
}

export interface UseLogoutActionReturn {
  signOut: () => void
  logoutPending: boolean
}

export interface UseUpgradeEligibilityReturn {
  showUpgrade: boolean
}

export interface UseMenuNavigationOptions {
  onNavigate?: () => void
  closeDrawer: () => void
}

export interface UseMenuNavigationReturn {
  navigate: (path: string) => void
  navigateFromDrawer: (path: string) => void
  selectUpgrade: () => void
  selectUpgradeFromDrawer: () => void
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
