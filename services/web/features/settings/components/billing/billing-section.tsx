"use client"

import { useRouter } from "next/navigation"

import { Button } from "@/components/ui/button"
import { PaymentMethodCard } from "@/features/settings/components/billing/payment-method-card"
import { PlanCard } from "@/features/settings/components/billing/plan-card"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { useUsage } from "@/features/settings/hooks/use-usage"

export function BillingSection() {
  const router = useRouter()
  const { usage, isPending, error, refetch } = useUsage()

  return (
    <SettingsSection title="Billing" description="Your current plan and usage.">
      <div className="space-y-6">
        {isPending ? (
          <p className="text-sm text-muted-foreground">Loading billing...</p>
        ) : error || !usage ? (
          <div className="space-y-3">
            <p className="text-sm text-destructive">Unable to load billing details.</p>
            <Button type="button" variant="outline" size="sm" onClick={refetch}>
              Try again
            </Button>
          </div>
        ) : (
          <>
            <PlanCard usage={usage} onUpgrade={() => router.push("/upgrade")} />
            <PaymentMethodCard />
          </>
        )}
      </div>
    </SettingsSection>
  )
}
