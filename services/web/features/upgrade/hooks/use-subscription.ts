"use client"

import { useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import type { SubscriptionApiResponse } from "@/features/upgrade/hooks/types"
import type { Subscription } from "@/lib/users/types"

export function useSubscription() {
  const queryClient = useQueryClient()

  const query = useQuery({
    queryKey: ["subscription"],
    staleTime: 60_000,
    queryFn: (): Promise<Subscription | null> =>
      fetchAuthedJson<SubscriptionApiResponse>("/api/subscription", queryClient).then(
        (data) => data.subscription,
      ),
  })

  return {
    subscription: query.data ?? null,
    isPending: query.isPending,
    error: query.error,
    refetch: () => void query.refetch(),
  }
}
