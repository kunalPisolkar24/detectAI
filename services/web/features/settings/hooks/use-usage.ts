"use client"

import { useEffect, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { useSession } from "next-auth/react"

import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import { getPreviewUsage, subscribePreviewUsage } from "@/features/settings/lib/preview-usage"
import type { UsageView } from "@/features/settings/types/settings"
import { publicEnv } from "@/lib/config/public-env"

type UsageResponse = {
  usage: UsageView
}

export function useUsage() {
  const queryClient = useQueryClient()
  const { data: session } = useSession()
  const userId = session?.user?.id ?? null
  const isPreview = publicEnv.envType === "preview"

  const [previewUsage, setPreviewUsage] = useState<UsageView | null>(null)
  useEffect(() => {
    if (!isPreview) return
    const sync = () => setPreviewUsage(getPreviewUsage(userId))
    sync()
    return subscribePreviewUsage(sync, userId)
  }, [isPreview, userId])

  const query = useQuery({
    queryKey: ["usage"],
    staleTime: 60_000,
    enabled: !isPreview,
    queryFn: (): Promise<UsageView> =>
      fetchAuthedJson<UsageResponse>("/api/usage", queryClient).then((data) => data.usage),
  })

  if (isPreview) {
    return {
      usage: previewUsage,
      isPending: previewUsage === null,
      error: null as Error | null,
      refetch: () => setPreviewUsage(getPreviewUsage(userId)),
    }
  }

  return {
    usage: query.data ?? null,
    isPending: query.isPending,
    error: query.error,
    refetch: () => void query.refetch(),
  }
}
