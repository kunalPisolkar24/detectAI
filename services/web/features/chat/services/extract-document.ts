import type { ExtractDocumentResponse } from "./types"

const EXTRACT_DOCUMENT_ENDPOINT = "/api/chat/extract"

const UNAVAILABLE_MESSAGE =
  "Document parsing is temporarily unavailable. Please try again later."

function fallbackMessageForStatus(status: number): string {
  switch (status) {
    case 400:
      return "A document file is required."
    case 401:
      return "Your session has expired. Please sign in again."
    case 413:
      return "The document is too large."
    case 415:
      return "Unsupported file type. Use a PDF, DOCX, or TXT file."
    case 422:
      return "The document is corrupt or unreadable."
    case 504:
      return "Extracting the document timed out. Please try again."
    default:
      return UNAVAILABLE_MESSAGE
  }
}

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
        : fallbackMessageForStatus(response.status)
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
