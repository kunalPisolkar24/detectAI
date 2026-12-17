import { useMutation } from "@tanstack/react-query"
import { useRef, useState } from "react"
import type { ChangeEvent } from "react"

import { extractDocument } from "../services/extract-document"

type UseDocumentExtractionOptions = {
  onTextExtracted: (text: string) => void
}

const EXTRACTION_FAILED_MESSAGE = "Failed to extract text from the document."

export function useDocumentExtraction({ onTextExtracted }: UseDocumentExtractionOptions) {
  const fileInputRef = useRef<HTMLInputElement>(null)
  const [error, setError] = useState<string | null>(null)

  const extraction = useMutation({
    mutationFn: extractDocument,
    onSuccess: ({ text }) => onTextExtracted(text),
    onError: (caught) =>
      setError(caught instanceof Error ? caught.message : EXTRACTION_FAILED_MESSAGE),
  })

  function openFilePicker() {
    setError(null)
    fileInputRef.current?.click()
  }

  function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ""

    if (!file) return

    setError(null)
    extraction.mutate(file)
  }

  function clearError() {
    setError(null)
  }

  return {
    fileInputRef,
    isExtracting: extraction.isPending,
    error,
    openFilePicker,
    handleFileChange,
    clearError,
  }
}
