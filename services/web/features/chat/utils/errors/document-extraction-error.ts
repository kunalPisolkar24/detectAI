export function documentExtractionErrorMessage(status: number): string | null {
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
      return null
  }
}
