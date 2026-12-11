"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"
import { signOut } from "next-auth/react"

type MeResponse = {
  user: {
    id: string
    name: string
    email: string
    image: string | null
  }
}

export function useMe() {
  const queryClient = useQueryClient()

  return useQuery({
    queryKey: ["me"],
    staleTime: 60_000,
    queryFn: async (): Promise<MeResponse["user"]> => {
      const response = await fetch("/api/me")
      if (response.status === 401) {
        // The users-service session is expired or revoked while the local
        // JWT is still valid; end the local session instead of dead-ending.
        queryClient.removeQueries()
        await signOut({ callbackUrl: "/login" })
        throw new Error("Unable to load profile")
      }
      if (!response.ok) throw new Error("Unable to load profile")
      const data = (await response.json()) as MeResponse
      return data.user
    },
  })
}
