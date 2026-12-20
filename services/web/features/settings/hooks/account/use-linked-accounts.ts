"use client"

import { useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"

import { fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import type {
  LinkedAccountsResponse,
  UseLinkedAccountsReturn,
} from "@/features/settings/hooks/account/interfaces"
import type { LinkedAccount, OAuthProvider } from "@/lib/users/types"

export function useLinkedAccounts(): UseLinkedAccountsReturn {
  const queryClient = useQueryClient()
  const [connectingProvider, setConnectingProvider] = useState<OAuthProvider | null>(null)

  const query = useQuery({
    queryKey: ["linked-accounts"],
    staleTime: Infinity,
    queryFn: (): Promise<LinkedAccount[]> =>
      fetchAuthedJson<LinkedAccountsResponse>("/api/linked-accounts", queryClient).then(
        (data) => data.accounts,
      ),
  })

  return {
    accounts: query.data ?? [],
    isPending: query.isPending,
    error: query.error,
    refetch: () => {
      void query.refetch()
    },
    isRefetching: query.isFetching,
    // Linking is a full-page OAuth redirect, not a fetch: navigation
    // leaves this page and returns to Settings when done.
    connectingProvider,
    link: (provider: OAuthProvider) => {
      setConnectingProvider(provider)
      // Full navigation is required: the target redirects out to the provider.
      const linkUrl = new URL("/api/linked-accounts/link", window.location.origin)
      linkUrl.searchParams.set("provider", provider)
      window.location.assign(linkUrl)
    },
  }
}
