"use client"

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import { toUserSession, type UserSession } from "@/features/settings/types/settings"
import type { SessionSummary } from "@/lib/users/client"

type SessionsResponse = {
  sessions: SessionSummary[]
}

export function useSessions() {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ["sessions"],
    staleTime: 60_000,
    queryFn: async (): Promise<UserSession[]> => {
      const data = await fetchAuthedJson<SessionsResponse>("/api/sessions", queryClient)
      return data.sessions.map(toUserSession)
    },
  })

  const revokeMutation = useMutation({
    retry: false,
    mutationFn: async (target: UserSession): Promise<void> => {
      await fetchAuthedJson("/api/sessions/revoke", queryClient, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ sessionId: target.id }),
      })
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["sessions"] })
    },
  })

  return {
    sessions: query.data ?? [],
    isPending: query.isPending,
    error: query.error,
    refetch: () => {
      void query.refetch()
    },
    revoke: revokeMutation.mutate,
    revokingId: revokeMutation.isPending ? (revokeMutation.variables?.id ?? null) : null,
    revokeError: revokeMutation.error,
  }
}
