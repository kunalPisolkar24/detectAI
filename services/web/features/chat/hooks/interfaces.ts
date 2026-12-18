import type { ChangeEvent, KeyboardEvent, RefObject } from "react"

import type { ChatMessage, MessageSubmission } from "@/features/chat/interfaces"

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

export interface UseChatSessionReturn {
  messages: ChatMessage[]
  chatId?: string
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
