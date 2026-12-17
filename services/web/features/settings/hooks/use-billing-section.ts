"use client"

import { useCallback } from "react"
import { useRouter } from "next/navigation"

import { useUsage } from "@/features/settings/hooks/use-usage"

export function useBillingSection() {
  const router = useRouter()
  const { usage, isPending, error, refetch, isRefetching } = useUsage()

  const onUpgrade = useCallback(() => {
    router.push("/upgrade")
  }, [router])

  return { usage, isPending, error, refetch, isRefetching, onUpgrade }
}
