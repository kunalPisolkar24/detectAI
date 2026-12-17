"use client"

import dynamic from "next/dynamic"

import { ErrorPill } from "@/components/ui/error-pill"
import { PaymentMethodCard } from "@/features/settings/components/billing/payment-method-card"
import { PlanCard } from "@/features/settings/components/billing/plan-card"
import { SettingsSection } from "@/features/settings/components/layout/settings-section"
import { useBillingSection } from "@/features/settings/hooks/use-billing-section"

function TransactionHistoryPlaceholder() {
  return (
    <div className="flex min-h-64 items-center justify-center rounded-xl border bg-card p-6">
      <p className="text-sm text-muted-foreground">Loading transactions...</p>
    </div>
  )
}

const TransactionHistory = dynamic(
  () =>
    import("@/features/settings/components/billing/transactions/transaction-history").then(
      (mod) => mod.TransactionHistory,
    ),
  { loading: () => <TransactionHistoryPlaceholder /> },
)

export function BillingSection() {
  const {
    usage,
    isPending,
    error,
    refetch,
    isRefetching,
    onUpgrade,
    transactionsRef,
    hasSeenTransactions,
  } = useBillingSection()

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
        {hasSeenTransactions ? (
          <TransactionHistory />
        ) : (
          <div ref={transactionsRef}>
            <TransactionHistoryPlaceholder />
          </div>
        )}
      </div>
    </SettingsSection>
  )
}
