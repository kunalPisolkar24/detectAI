"use client"

import { CreditCard, MonitorSmartphone, User } from "lucide-react"
import { cn } from "cn"

import type { SettingsSectionId } from "@/features/settings/types/settings"

const SECTIONS: { id: SettingsSectionId; label: string; icon: typeof User }[] = [
  { id: "profile", label: "Profile", icon: User },
  { id: "account", label: "Account", icon: MonitorSmartphone },
  { id: "billing", label: "Billing", icon: CreditCard },
]

interface SettingsNavProps {
  active: SettingsSectionId
  onChange: (section: SettingsSectionId) => void
  orientation?: "vertical" | "horizontal"
  className?: string
}

export function SettingsNav({
  active,
  onChange,
  orientation = "vertical",
  className,
}: SettingsNavProps) {
  const horizontal = orientation === "horizontal"

  return (
    <nav
      aria-label="Settings"
      className={cn(
        horizontal ? "flex gap-2 overflow-x-auto pb-1" : "flex flex-col gap-1",
        className,
      )}
    >
      {SECTIONS.map((section) => {
        const Icon = section.icon
        const isActive = active === section.id
        return (
          <button
            key={section.id}
            type="button"
            aria-current={isActive ? "page" : undefined}
            onClick={() => onChange(section.id)}
            className={cn(
              "flex shrink-0 items-center gap-3 text-sm font-medium whitespace-nowrap transition-colors",
              horizontal ? "rounded-full px-4 py-2" : "rounded-lg px-4 py-2.5",
              isActive
                ? "bg-secondary text-foreground shadow-sm"
                : "text-muted-foreground hover:bg-secondary/50 hover:text-foreground",
            )}
          >
            <Icon className="size-4" aria-hidden="true" />
            {section.label}
          </button>
        )
      })}
    </nav>
  )
}
