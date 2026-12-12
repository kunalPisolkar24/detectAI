"use client"

import { Button } from "@/components/ui/button"
import { PROVIDERS } from "@/features/settings/components/account/constants"
import { LinkedAccountRow } from "@/features/settings/components/account/linked-account-row"
import { useLinkedAccounts } from "@/features/settings/hooks/use-linked-accounts"

export function LinkedAccounts() {
  const { accounts, isPending, error, refetch, link } = useLinkedAccounts()

  if (isPending) {
    return <p className="text-sm text-muted-foreground">Loading linked accounts...</p>
  }

  if (error) {
    return (
      <div className="space-y-3">
        <p className="text-sm text-destructive">Unable to load linked accounts.</p>
        <Button type="button" variant="outline" size="sm" onClick={refetch}>
          Try again
        </Button>
      </div>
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
