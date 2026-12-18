import type { ChangeEvent, KeyboardEvent, RefObject } from "react"

import type { MessageSubmission } from "@/features/chat/interfaces"

export interface UseMessageInputOptions {
  onSubmit?: (submission: MessageSubmission) => void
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
