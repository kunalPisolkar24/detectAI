import { MAX_CHAT_TITLE_LENGTH } from "../../constants"

export function toValidChatTitle(title: string): string | null {
  const trimmed = title.trim()

  if (trimmed.length === 0 || [...trimmed].length > MAX_CHAT_TITLE_LENGTH) {
    return null
  }

  return trimmed
}
