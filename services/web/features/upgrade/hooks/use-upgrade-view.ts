"use client"

import { useCallback, useEffect } from "react"
import { useRouter } from "next/navigation"

import type { PricingPlan } from "@/features/landing/interfaces"
import { useUsage } from "@/features/settings/hooks/use-usage"
import { CHAT_ROUTE } from "@/features/upgrade/constants"
import type { UseUpgradeViewReturn } from "@/features/upgrade/hooks/interfaces"
import { usePaddleCheckout } from "@/features/upgrade/hooks/use-paddle-checkout"
import { checkoutCtaState } from "@/features/upgrade/utils/checkout-cta"

export function useUpgradeView(): UseUpgradeViewReturn {
  const router = useRouter()
  const { usage, isPending, error, refetch } = useUsage()

  const handleActivated = useCallback(() => {
    router.replace(CHAT_ROUTE)
  }, [router])

  const shouldInitCheckout = !isPending && !error && usage !== null && !usage.premium

  const checkout = usePaddleCheckout({
    onActivated: handleActivated,
    enabled: shouldInitCheckout,
  })

  useEffect(() => {
    if (usage?.premium) router.replace(CHAT_ROUTE)
  }, [router, usage])

  const handleBack = useCallback(() => {
    router.back()
  }, [router])

  const ctaStateForPlan = useCallback(
    (plan: PricingPlan) => checkoutCtaState(plan, checkout.status),
    [checkout.status],
  )

  return {
    usage,
    isPending,
    error,
    onRetry: refetch,
    onBack: handleBack,
    checkoutStatus: checkout.status,
    openCheckout: checkout.openCheckout,
    ctaStateForPlan,
    showComingSoonNote: checkout.status === "unconfigured",
  }
}
