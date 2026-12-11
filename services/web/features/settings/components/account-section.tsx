"use client"

import type { ReactNode } from "react"

import { BadgeCheck, CircleAlert } from "lucide-react"

import { Badge } from "@/components/ui/badge"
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
  const { data: user, isPending, error } = useMe()

  return (
    <SettingsSection title="Account" description="Account details, active sessions, and sign-out.">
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
          <h3 className="text-base font-semibold">Active sessions</h3>
          <SessionList />
        </div>

        <div className="space-y-3 border-t pt-6">
          <h3 className="text-base font-semibold">Sign out</h3>
          <SignOutControls />
        </div>
      </div>
    </SettingsSection>
  )
}
