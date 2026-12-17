import { useCallback, useRef, useState } from "react"
import type { ChangeEvent, KeyboardEvent } from "react"

import { MAX_TEXT_LENGTH, MIN_TEXT_LENGTH } from "../constants"
import { useDocumentExtraction } from "./use-document-extraction"
import { useTextareaAutosize } from "./use-textarea-autosize"

export function useMessageInput() {
  const [value, setValue] = useState("")
  const textareaRef = useRef<HTMLTextAreaElement>(null)

  useTextareaAutosize(textareaRef, value)

  const appendExtractedText = useCallback((text: string) => {
    setValue((current) => {
      const separator = current && text ? "\n\n" : ""
      return `${current}${separator}${text}`.slice(0, MAX_TEXT_LENGTH)
    })
  }, [])

  const extraction = useDocumentExtraction({ onTextExtracted: appendExtractedText })

  const canSubmit = value.length >= MIN_TEXT_LENGTH && !extraction.isExtracting

  function handleChange(event: ChangeEvent<HTMLTextAreaElement>) {
    extraction.clearError()
    setValue(event.target.value)
  }

  function handleSubmit() {
    if (!canSubmit) return

    setValue("")
    textareaRef.current?.focus()
  }

  function handleKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== "Enter" || event.shiftKey || event.nativeEvent.isComposing) return
    if (!canSubmit) return

    event.preventDefault()
    handleSubmit()
  }

  return {
    value,
    canSubmit,
    textareaRef,
    fileInputRef: extraction.fileInputRef,
    isExtracting: extraction.isExtracting,
    extractionError: extraction.error,
    openFilePicker: extraction.openFilePicker,
    handleFileChange: extraction.handleFileChange,
    handleChange,
    handleKeyDown,
    handleSubmit,
  }
}
