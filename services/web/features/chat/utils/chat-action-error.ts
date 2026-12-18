import { AuthedFetchError } from "@/features/settings/services/query-fetcher"

export function chatActionErrorMessage(error: unknown, fallback: string): string {
  const code = error instanceof AuthedFetchError ? error.code : undefined

  if (code === "invalid_argument") {
    return "Titles must be between 1 and 200 characters."
  }
  if (code === "not_found") {
    return "That chat no longer exists."
  }

  return fallback
}
