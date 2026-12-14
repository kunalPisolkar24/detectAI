import { Suspense } from "react"
import type { Metadata } from "next"

import { SettingsView } from "@/features/settings/components/layout/settings-view"

export const metadata: Metadata = {
  title: "Settings | Detect AI",
  description: "Manage your Detect AI profile, account, and billing",
}

export default function SettingsPage() {
  return (
    <main className="flex-1 overflow-y-auto">
      <Suspense>
        <SettingsView />
      </Suspense>
    </main>
  )
}
