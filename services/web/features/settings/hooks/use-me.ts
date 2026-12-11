"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import type { UserProfile } from "@/features/settings/types/settings"

type MeResponse = {
  user: UserProfile
}

export function useMe() {
  const queryClient = useQueryClient()

  return useQuery({
    queryKey: ["me"],
    staleTime: 60_000,
    queryFn: (): Promise<UserProfile> =>
      fetchAuthedJson<MeResponse>("/api/me", queryClient).then((data) => data.user),
  })
}
