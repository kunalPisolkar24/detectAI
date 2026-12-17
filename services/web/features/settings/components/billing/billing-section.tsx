"use client"

import { ErrorPill } from "@/components/ui/error-pill"
import { PaymentMethodCard } from "@/features/settings/components/billing/payment-method-card"
import { TransactionHistory } from "@/features/settings/components/billing/transactions/transaction-history"
import { PlanCard } from "@/features/settings/components/billing/plan-card"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { useBillingSection } from "@/features/settings/hooks/use-billing-section"

export function BillingSection() {
  const { usage, isPending, error, refetch, isRefetching, onUpgrade } = useBillingSection()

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
            <PlanCard usage={usage} onUpgrade={onUpgrade} />
            <PaymentMethodCard />
          </>
        )}
        <TransactionHistory />
      </div>
    </SettingsSection>
  )
}
