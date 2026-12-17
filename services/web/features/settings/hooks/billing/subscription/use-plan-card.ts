"use client"

import { useMemo } from "react"

import { useManageSubscriptionDialog } from "@/features/settings/hooks/billing/subscription/use-manage-subscription-dialog"
import { useSubscription } from "@/features/upgrade/hooks/use-subscription"
import { getSubscriptionDisplay } from "@/features/settings/utils/billing/subscription-state"

export function usePlanCard({ hasPremiumUsage }: { hasPremiumUsage: boolean }) {
  const { subscription } = useSubscription()
  const manageDialog = useManageSubscriptionDialog(subscription)

  const display = useMemo(
    () => getSubscriptionDisplay(subscription, hasPremiumUsage),
    [subscription, hasPremiumUsage],
  )

  const { onOpenManage, ...dialogProps } = manageDialog

  return {
    subscription,
    display,
    onManageSubscription: onOpenManage,
    manageDialog: dialogProps,
  }
}
