"use client"

import { useSubscription } from "@/features/upgrade/hooks/use-subscription"

export function usePaymentAddress() {
  const { subscription, isPending, error, refetch, isRefetching } = useSubscription()

  return {
    subscription: subscription ?? null,
    address: subscription?.address ?? null,
    isPending,
    error,
    refetch: () => void refetch(),
    isRefetching,
  }
}
