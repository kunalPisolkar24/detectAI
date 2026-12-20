import type { ExtractDocumentResponse } from "@/features/chat/services/analysis/interfaces"
import { documentExtractionErrorMessage } from "@/features/chat/utils/errors/document-extraction-error"

const EXTRACT_DOCUMENT_ENDPOINT = "/api/chat/extract"

const UNAVAILABLE_MESSAGE =
  "Document parsing is temporarily unavailable. Please try again later."

export async function extractDocument(file: File): Promise<ExtractDocumentResponse> {
  const formData = new FormData()
  formData.append("file", file)

  let response: Response
  try {
    response = await fetch(EXTRACT_DOCUMENT_ENDPOINT, {
      method: "POST",
      body: formData,
    })
  } catch {
    throw new Error(UNAVAILABLE_MESSAGE)
  }

  const payload: unknown = await response.json().catch(() => null)

  if (!response.ok) {
    const message =
      payload !== null &&
      typeof payload === "object" &&
      "error" in payload &&
      typeof payload.error === "string"
        ? payload.error
        : (documentExtractionErrorMessage(response.status) ?? UNAVAILABLE_MESSAGE)
    throw new Error(message)
  }

  if (
    payload === null ||
    typeof payload !== "object" ||
    !("text" in payload) ||
    typeof payload.text !== "string"
  ) {
    throw new Error(UNAVAILABLE_MESSAGE)
  }

  return {
    text: payload.text,
    truncated: "truncated" in payload && payload.truncated === true,
  }
}
