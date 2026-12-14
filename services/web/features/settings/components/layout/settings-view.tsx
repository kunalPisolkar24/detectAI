"use client"

import { useEffect, useState } from "react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"

import { FadeIn } from "@/components/motion/fade-in"
import { AccountSection } from "@/features/settings/components/account/account-section"
import { BillingSection } from "@/features/settings/components/billing/billing-section"
import { SettingsNav } from "@/features/settings/components/layout/settings-sidebar"
import { ProfileSection } from "@/features/settings/components/profile/profile-section"
import type { SettingsSectionId } from "@/features/settings/types"

export function SettingsView() {
  const searchParams = useSearchParams()
  const pathname = usePathname()
  const router = useRouter()

  const linkParam = searchParams.get("link")
  const linkErrorParam = searchParams.get("link_error")
  const hasLinkOutcome = linkParam !== null || linkErrorParam !== null

  const [activeSection, setActiveSection] = useState<SettingsSectionId>(
    hasLinkOutcome ? "account" : "profile",
  )

  useEffect(() => {
    if (!hasLinkOutcome) return
    const params = new URLSearchParams(searchParams.toString())
    params.delete("link")
    params.delete("link_error")
    params.delete("provider")
    const query = params.toString()
    router.replace(query ? `${pathname}?${query}` : pathname, { scroll: false })
    // Runs once on mount; the Account section captures link_error on its first render, before this strips it.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hasLinkOutcome])

  return (
    <div className="w-full max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <h1 className="font-display text-2xl font-medium sm:text-3xl">Settings</h1>

      <div className="mt-8 flex flex-col gap-8 lg:flex-row">
        <SettingsNav
          active={activeSection}
          onChange={setActiveSection}
          orientation="vertical"
          className="hidden w-60 shrink-0 self-start lg:flex"
        />
        <SettingsNav
          active={activeSection}
          onChange={setActiveSection}
          orientation="horizontal"
          className="lg:hidden"
        />

        <div className="min-w-0 flex-1">
          <FadeIn key={activeSection} duration={0.3} y={8} className="min-w-0 flex-1">
            {activeSection === "profile" ? <ProfileSection /> : null}
            {activeSection === "account" ? <AccountSection /> : null}
            {activeSection === "billing" ? <BillingSection /> : null}
          </FadeIn>
        </div>
      </div>
    </div>
  )
}
