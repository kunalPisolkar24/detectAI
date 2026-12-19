import type { ChangeEvent, KeyboardEvent, RefObject } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"
import type { ChatSummary } from "@/lib/users/types"

import type { AnalysisStreamEvent, StreamAnalysisInput } from "../services/types"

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
  kind: "rename" | "delete"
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
