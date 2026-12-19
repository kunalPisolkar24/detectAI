"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import type { MeResponse } from "@/features/settings/hooks/types"
import type { UserProfile } from "@/features/settings/types"

export function useMe({ enabled = true }: { enabled?: boolean } = {}) {
  const queryClient = useQueryClient()

  return useQuery({
    queryKey: ["me"],
    staleTime: Infinity,
    enabled,
    queryFn: (): Promise<UserProfile> =>
      fetchAuthedJson<MeResponse>("/api/me", queryClient).then((data) => data.user),
  })
}
