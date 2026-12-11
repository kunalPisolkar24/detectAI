"use client"

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { signOut, useSession } from "next-auth/react"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import { toUserSession, type UserSession } from "@/features/settings/types/settings"
import type { SessionSummary } from "@/lib/users/client"
import { publicEnv } from "@/lib/config/public-env"

type SessionsResponse = {
  sessions: SessionSummary[]
}

function previewSessions(userId: string | null): UserSession[] {
  return [
    {
      id: userId ? `preview:${userId}` : "preview:current",
      createdAt: null,
      lastSeenAt: new Date().toISOString(),
      expiresAt: null,
      ipAddress: "",
      browser: "",
      browserVersion: "",
      os: "",
      deviceType: "",
      countryCode: "",
      city: "",
      current: true,
    },
  ]
}

export function useSessions() {
  const queryClient = useQueryClient()
  const { data: session } = useSession()
  const userId = session?.user?.id ?? null
  const isPreview = publicEnv.envType === "preview"

  const query = useQuery({
    queryKey: ["sessions"],
    staleTime: 60_000,
    enabled: !isPreview,
    queryFn: async (): Promise<UserSession[]> => {
      const data = await fetchAuthedJson<SessionsResponse>("/api/sessions", queryClient)
      return data.sessions.map(toUserSession)
    },
  })

  const revokeMutation = useMutation({
    retry: false,
    mutationFn: async (target: UserSession): Promise<void> => {
      if (isPreview) {
        if (!target.current) return
        queryClient.removeQueries()
        await signOut({ callbackUrl: "/login" })
        return
      }
      await fetchAuthedJson(
        "/api/sessions/revoke",
        queryClient,
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ sessionId: target.id }),
        },
      )
    },
    onSuccess: () => {
      if (!isPreview) {
        void queryClient.invalidateQueries({ queryKey: ["sessions"] })
      }
    },
  })

  return {
    sessions: isPreview ? previewSessions(userId) : (query.data ?? []),
    isPending: isPreview ? false : query.isPending,
    error: isPreview ? null : query.error,
    refetch: () => {
      if (!isPreview) void query.refetch()
    },
    revoke: revokeMutation.mutate,
    revokingId: revokeMutation.isPending ? (revokeMutation.variables?.id ?? null) : null,
    revokeError: revokeMutation.error,
  }
}
