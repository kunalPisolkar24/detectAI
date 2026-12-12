"use client"

import { useState } from "react"
import { useSearchParams } from "next/navigation"

import { ErrorPill } from "@/components/ui/error-pill"
import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import { AccountDetails } from "@/features/settings/components/account/account-details"
import { LinkedAccounts } from "@/features/settings/components/account/linked-accounts"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { SessionList } from "@/features/settings/components/sessions/session-list"
import { SignOutControls } from "@/features/settings/components/sessions/sign-out-controls"

export function AccountSection() {
  const searchParams = useSearchParams()
  // Captured once on mount so stripping link_error from the URL does not
  // clear it; unmounting on tab change discards it.
  const [linkError] = useState<string | null>(() => {
    const linkErrorParam = searchParams.get("link_error")
    if (!linkErrorParam) return null
    return AUTH_ERROR_MESSAGES[linkErrorParam] ?? AUTH_ERROR_MESSAGES.unknown
  })

  return (
    <SettingsSection
      title="Account"
      description="Account details, linked accounts, active sessions, and sign-out."
    >
      <div className="space-y-8">
        <AccountDetails />

        <div className="space-y-3">
          <h3 className="text-base font-semibold">Linked accounts</h3>
          {linkError ? <ErrorPill className="mx-0">{linkError}</ErrorPill> : null}
          <LinkedAccounts />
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
