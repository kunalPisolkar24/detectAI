"use client"

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import type { UserSession } from "@/features/settings/interfaces"
import type {
  SessionsResponse,
  UseSessionsReturn,
} from "@/features/settings/hooks/sessions/interfaces"
import { fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import { toUserSession } from "@/features/settings/utils/sessions/to-user-session"

export function useSessions(): UseSessionsReturn {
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
    isRefetching: query.isFetching,
    revoke: revokeMutation.mutate,
    revokingId: revokeMutation.isPending ? (revokeMutation.variables?.id ?? null) : null,
    revokeError: revokeMutation.error,
  }
}
