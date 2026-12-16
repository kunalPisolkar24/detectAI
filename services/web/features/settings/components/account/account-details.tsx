"use client"

import { BadgeCheck, CircleAlert } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { DetailCard } from "@/components/ui/detail-card"
import { ErrorPill } from "@/components/ui/error-pill"
import { useMe } from "@/features/settings/hooks/use-me"
import { formatDate } from "@/features/settings/utils/format-date"

export function AccountDetails() {
  const { data: user, isPending, error, refetch, isFetching } = useMe()

  return (
    <div className="space-y-3">
      <h3 className="text-base font-semibold">Account details</h3>
      {isPending ? (
        <p className="text-sm text-muted-foreground">Loading account details...</p>
      ) : error || !user ? (
        <ErrorPill onRetry={refetch} isRetrying={isFetching}>
          Unable to load account details.
        </ErrorPill>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          <DetailCard label="Email">
            <span className="flex flex-wrap items-center gap-2">
              <span>{user.email}</span>
              {user.emailVerified ? (
                <Badge variant="success">
                  <BadgeCheck aria-hidden="true" />
                  Verified
                </Badge>
              ) : (
                <Badge variant="outline">
                  <CircleAlert aria-hidden="true" />
                  Not verified
                </Badge>
              )}
            </span>
          </DetailCard>
          <DetailCard label="Member since">{formatDate(user.createdAt) ?? "—"}</DetailCard>
        </div>
      )}
    </div>
  )
}
