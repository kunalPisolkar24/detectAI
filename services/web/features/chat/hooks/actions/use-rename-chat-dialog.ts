"use client"

import { useState } from "react"
import type { ChangeEvent, FormEvent } from "react"

import type {
  UseRenameChatDialogOptions,
  UseRenameChatDialogReturn,
} from "@/features/chat/hooks/actions/interfaces"
import { toValidChatTitle } from "@/features/chat/utils/chat/chat-title"
import { useIsMobile } from "@/hooks/use-mobile"

export function useRenameChatDialog({
  chat,
  isPending,
  onClose,
  onSubmit,
}: UseRenameChatDialogOptions): UseRenameChatDialogReturn {
  const isMobile = useIsMobile()
  const [draftTitle, setDraftTitle] = useState(chat.title)

  const validTitle = toValidChatTitle(draftTitle)
  const canSubmit = validTitle !== null && validTitle !== chat.title && !isPending

  function handleTitleChange(event: ChangeEvent<HTMLInputElement>) {
    setDraftTitle(event.target.value)
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (canSubmit) onSubmit(validTitle)
  }

  function handleOpenChange(open: boolean) {
    if (!open && !isPending) onClose()
  }

  return {
    isMobile: Boolean(isMobile),
    draftTitle,
    titleCount: [...draftTitle.trim()].length,
    canSubmit,
    handleTitleChange,
    handleSubmit,
    handleOpenChange,
  }
}
