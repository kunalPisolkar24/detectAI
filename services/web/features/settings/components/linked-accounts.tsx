"use client"

import { Github01Icon, GoogleIcon } from "@hugeicons/core-free-icons"
import { HugeiconsIcon } from "@hugeicons/react"
import { BadgeCheck } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { useLinkedAccounts } from "@/features/settings/hooks/use-linked-accounts"
import { formatDate, formatShortDate } from "@/features/settings/utils/format-date"
import type { OAuthProvider } from "@/lib/users/client"

const PROVIDERS: { id: OAuthProvider; label: string; icon: typeof GoogleIcon }[] = [
  { id: "google", label: "Google", icon: GoogleIcon },
  { id: "github", label: "GitHub", icon: Github01Icon },
]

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
        {PROVIDERS.map((provider) => {
          const connected = accounts.find((account) => account.provider === provider.id)
          const connectedOn = connected ? formatDate(connected.connectedAt) : null
          const connectedOnShort = connected ? formatShortDate(connected.connectedAt) : null

          return (
            <li key={provider.id} className="flex flex-wrap items-center gap-4 p-4">
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg border border-purple-500/50 bg-purple-500/10 text-purple-600 dark:border-purple-400/50 dark:bg-purple-500/20 dark:text-purple-400">
                <HugeiconsIcon icon={provider.icon} size={24} aria-hidden="true" className="size-6" />
              </span>

              <div className="min-w-0 flex-1 basis-48 space-y-1">
                <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  {provider.label}
                  {connected ? (
                    <Badge variant="success">
                      <BadgeCheck aria-hidden="true" />
                      Connected
                    </Badge>
                  ) : null}
                </p>
                {connected ? (
                  connectedOn ? (
                    <p className="truncate text-xs text-muted-foreground">
                      Connected{" "}
                      <span className="hidden md:inline">{connectedOn}</span>
                      <span className="md:hidden">{connectedOnShort}</span>
                    </p>
                  ) : null
                ) : (
                  <p className="text-xs text-muted-foreground">Not connected.</p>
                )}
              </div>

              {!connected ? (
                <Button type="button" variant="outline" size="sm" onClick={() => link(provider.id)}>
                  Connect
                </Button>
              ) : null}
            </li>
          )
        })}
      </ul>
      <p className="text-xs text-muted-foreground">
        The provider account email must match your account email.
      </p>
    </div>
  )
}
