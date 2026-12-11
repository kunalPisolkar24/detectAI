"use client"

import { useState } from "react"

import { FadeIn } from "@/components/motion/fade-in"
import { AccountSection } from "@/features/settings/components/account-section"
import { BillingSection } from "@/features/settings/components/billing-section"
import { ProfileSection } from "@/features/settings/components/profile-section"
import { SettingsNav } from "@/features/settings/components/settings-sidebar"
import type { SettingsSectionId } from "@/features/settings/types/settings"

export function SettingsView() {
  const [activeSection, setActiveSection] = useState<SettingsSectionId>("profile")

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

        <FadeIn key={activeSection} duration={0.3} y={8} className="min-w-0 flex-1">
          {activeSection === "profile" ? <ProfileSection /> : null}
          {activeSection === "account" ? <AccountSection /> : null}
          {activeSection === "billing" ? <BillingSection /> : null}
        </FadeIn>
      </div>
    </div>
  )
}
