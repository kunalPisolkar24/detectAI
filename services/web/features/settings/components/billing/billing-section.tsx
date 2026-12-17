"use client"

import { useRouter } from "next/navigation"

import { ErrorPill } from "@/components/ui/error-pill"
import { PaymentMethodCard } from "@/features/settings/components/billing/payment-method-card"
import { TransactionHistory } from "@/features/settings/components/billing/transactions/transaction-history"
import { PlanCard } from "@/features/settings/components/billing/plan-card"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { useUsage } from "@/features/settings/hooks/use-usage"

export function BillingSection() {
  const router = useRouter()
  const { usage, isPending, error, refetch, isRefetching } = useUsage()

  return (
    <SettingsSection title="Billing" description="Your current plan and usage.">
      <div className="space-y-6">
        {isPending ? (
          <p className="text-sm text-muted-foreground">Loading billing...</p>
        ) : error || !usage ? (
          <ErrorPill onRetry={refetch} isRetrying={isRefetching}>
            Unable to load billing details.
          </ErrorPill>
        ) : (
          <>
            <PlanCard usage={usage} onUpgrade={() => router.push("/upgrade")} />
            <PaymentMethodCard />
          </>
        )}
        <TransactionHistory />
      </div>
    </SettingsSection>
  )
}
