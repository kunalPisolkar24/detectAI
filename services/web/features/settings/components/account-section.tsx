"use client"

import { useState, type ReactNode } from "react"
import { useSearchParams } from "next/navigation"

import { BadgeCheck, CircleAlert } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { ErrorPill } from "@/components/ui/error-pill"
import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import { LinkedAccounts } from "@/features/settings/components/linked-accounts"
import { SessionList } from "@/features/settings/components/session-list"
import { SettingsSection } from "@/features/settings/components/settings-section"
import { SignOutControls } from "@/features/settings/components/sign-out-controls"
import { useMe } from "@/features/settings/hooks/use-me"
import { formatDate } from "@/features/settings/utils/format-date"

function DetailCard({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="rounded-xl border bg-card p-4">
      <p className="text-[11px] font-bold tracking-widest text-muted-foreground uppercase">{label}</p>
      <div className="mt-1.5 text-sm font-medium break-words">{children}</div>
    </div>
  )
}

export function AccountSection() {
  const searchParams = useSearchParams()
  // Captured once on mount so stripping link_error from the URL does not
  // clear it; unmounting on tab change discards it.
  const [linkError] = useState<string | null>(() => {
    const linkErrorParam = searchParams.get("link_error")
    if (!linkErrorParam) return null
    return AUTH_ERROR_MESSAGES[linkErrorParam] ?? AUTH_ERROR_MESSAGES.unknown
  })

  const { data: user, isPending, error } = useMe()

  return (
    <SettingsSection
      title="Account"
      description="Account details, linked accounts, active sessions, and sign-out."
    >
      <div className="space-y-8">
        <div className="space-y-3">
          <h3 className="text-base font-semibold">Account details</h3>
          {isPending ? (
            <p className="text-sm text-muted-foreground">Loading account details...</p>
          ) : error || !user ? (
            <p className="text-sm text-destructive">Unable to load account details.</p>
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

        <div className="space-y-3">
          <h3 className="text-base font-semibold">Linked accounts</h3>
          {linkError ? <ErrorPill className="mx-0">{linkError}</ErrorPill> : null}
          <LinkedAccounts email={user?.email} />
        </div>

        <div className="space-y-3">
          <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
            <h3 className="text-base font-semibold">Active sessions</h3>
            <SignOutControls />
          </div>
          <SessionList />
        </div>
      </div>
    </SettingsSection>
  )
}
