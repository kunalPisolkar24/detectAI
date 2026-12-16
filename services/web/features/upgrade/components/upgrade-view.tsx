"use client"

import { useEffect } from "react"
import { useRouter } from "next/navigation"

import { Button } from "@/components/ui/button"
import { PricingPlans } from "@/features/landing/components/pricing"
import { useUsage } from "@/features/settings/hooks/use-usage"
import { ComingSoonNote } from "@/features/upgrade/components/coming-soon-note"
import { UpgradeHeader } from "@/features/upgrade/components/upgrade-header"
import { FREE_PLAN_ID, UPGRADE_TEXT } from "@/features/upgrade/constants"

const SHELL_CLASS = "mx-auto w-full max-w-7xl px-4 py-8 sm:px-6 lg:px-8"

export function UpgradeView() {
  const router = useRouter()
  const { usage, isPending, error, refetch } = useUsage()

  useEffect(() => {
    if (usage?.premium) router.replace("/chat")
  }, [router, usage])

  if (isPending) {
    return (
      <div className={SHELL_CLASS}>
        <p className="text-sm text-muted-foreground">{UPGRADE_TEXT.loading}</p>
      </div>
    )
  }

  if (error || !usage) {
    return (
      <div className={SHELL_CLASS}>
        <div className="space-y-3">
          <p className="text-sm text-destructive">{UPGRADE_TEXT.error}</p>
          <Button type="button" variant="outline" size="sm" onClick={refetch}>
            {UPGRADE_TEXT.retry}
          </Button>
        </div>
      </div>
    )
  }

  if (usage.premium) return null

  return (
    <div className={SHELL_CLASS}>
      <UpgradeHeader onBack={() => router.back()} />
      <PricingPlans
        stackedUntilLg
        currentPlanId={FREE_PLAN_ID}
        ctaLabelForPlan={() => UPGRADE_TEXT.comingSoon}
        isCtaDisabledForPlan={() => true}
      />
      <ComingSoonNote />
    </div>
  )
}
