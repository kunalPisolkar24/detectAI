import type { Metadata } from "next"

import { SettingsView } from "@/features/settings/components/settings-view"

export const metadata: Metadata = {
  title: "Settings | Detect AI",
  description: "Manage your Detect AI profile, account, and billing",
}

export default function SettingsPage() {
  return (
    <main className="flex-1 overflow-y-auto">
      <SettingsView />
    </main>
  )
}
