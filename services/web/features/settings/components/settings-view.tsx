"use client"

import { useEffect, useState } from "react"
import { BadgeCheck } from "lucide-react"
import { usePathname, useRouter, useSearchParams } from "next/navigation"

import { FadeIn } from "@/components/motion/fade-in"
import { ErrorPill } from "@/components/ui/error-pill"
import { AUTH_ERROR_MESSAGES } from "@/features/auth/constants"
import { AccountSection } from "@/features/settings/components/account-section"
import { BillingSection } from "@/features/settings/components/billing-section"
import { ProfileSection } from "@/features/settings/components/profile-section"
import { SettingsNav } from "@/features/settings/components/settings-sidebar"
import type { SettingsSectionId } from "@/features/settings/types/settings"

type LinkBanner = { kind: "success" | "error"; message: string }

function providerLabel(value: string | null): string {
  return value === "github" ? "GitHub" : value === "google" ? "Google" : "Social"
}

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
  const [banner] = useState<LinkBanner | null>(() => {
    if (linkParam === "linked") {
      return {
        kind: "success",
        message: `${providerLabel(searchParams.get("provider"))} account connected.`,
      }
    }
    if (linkErrorParam) {
      return {
        kind: "error",
        message: AUTH_ERROR_MESSAGES[linkErrorParam] ?? AUTH_ERROR_MESSAGES.unknown,
      }
    }
    return null
  })

  useEffect(() => {
    if (!hasLinkOutcome) return
    const params = new URLSearchParams(searchParams.toString())
    params.delete("link")
    params.delete("link_error")
    params.delete("provider")
    const query = params.toString()
    router.replace(query ? `${pathname}?${query}` : pathname, { scroll: false })
    // Runs once on mount; the banner above already captured the outcome.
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

        <div className="min-w-0 flex-1 space-y-4">
          {banner?.kind === "error" ? (
            <ErrorPill className="sm:mx-0">{banner.message}</ErrorPill>
          ) : banner ? (
            <span
              role="status"
              className="mx-auto flex w-full max-w-full items-center justify-center gap-2 rounded-md border border-emerald-500/20 bg-emerald-500/10 px-3 py-2 text-center text-sm font-medium text-emerald-700 break-words sm:mx-0 sm:w-fit dark:border-emerald-400/30 dark:text-emerald-400"
            >
              <BadgeCheck className="size-4 shrink-0" aria-hidden="true" />
              {banner.message}
            </span>
          ) : null}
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
