import type { QueryClient } from "@tanstack/react-query"
import { signOut } from "next-auth/react"

export async function fetchAuthedJson<T>(
  url: string,
  queryClient: QueryClient,
  init?: RequestInit,
): Promise<T> {
  const response = await fetch(url, init)
  if (response.status === 401) {
    // The users-service session is expired or revoked while the local
    // JWT is still valid; end the local session instead of dead-ending.
    queryClient.removeQueries()
    await signOut({ callbackUrl: "/login" })
    throw new Error("Unable to load data")
  }
  if (!response.ok) throw new Error("Unable to load data")
  return (await response.json()) as T
}
