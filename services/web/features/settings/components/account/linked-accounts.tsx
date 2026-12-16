"use client"

import { ErrorPill } from "@/components/ui/error-pill"
import { PROVIDERS } from "@/features/settings/components/account/constants"
import { LinkedAccountRow } from "@/features/settings/components/account/linked-account-row"
import { useLinkedAccounts } from "@/features/settings/hooks/use-linked-accounts"

export function LinkedAccounts() {
  const { accounts, isPending, error, refetch, isRefetching, link } = useLinkedAccounts()

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Loading linked accounts...</p>
  }

  if (error) {
    return (
      <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
        Unable to load linked accounts.
      </ErrorPill>
    )
  }

  return (
    <div className="space-y-3">
      <ul className="divide-y rounded-xl border bg-card">
        {PROVIDERS.map((provider) => (
          <LinkedAccountRow
            key={provider.id}
            provider={provider}
            account={accounts.find((account) => account.provider === provider.id)}
            onConnect={link}
          />
        ))}
      </ul>
      <p className="text-xs text-muted-foreground">
        The provider account email must match your account email.
      </p>
    </div>
  )
}
