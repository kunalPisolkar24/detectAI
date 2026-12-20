"use client"

import { useCallback, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { useTheme } from "next-themes"

import { toast } from "@/components/ui/toast"
import { PAYMENT_METHOD_UPDATE_TEXT } from "@/features/settings/hooks/billing/payment-method/errors"
import type {
  UseOpenPaymentMethodUpdateOptions,
  UseOpenPaymentMethodUpdateReturn,
} from "@/features/settings/hooks/billing/payment-method/interfaces"
import { fetchAuthedJson } from "@/features/settings/services/query-fetcher"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"
import { openPaddleTransactionCheckout } from "@/features/upgrade/services/paddle"

export function useOpenPaymentMethodUpdate({
  isBusy,
}: UseOpenPaymentMethodUpdateOptions): UseOpenPaymentMethodUpdateReturn {
  const queryClient = useQueryClient()
  const { resolvedTheme } = useTheme()
  const [isOpening, setIsOpening] = useState(false)
  const openingRef = useRef(false)

  const resetOpening = useCallback(() => {
    openingRef.current = false
    setIsOpening(false)
  }, [])

  const openUpdate = useCallback(async () => {
    if (openingRef.current || isBusy) return
    openingRef.current = true
    setIsOpening(true)

    try {
      const { transactionId } = await fetchAuthedJson<{ transactionId: string }>(
        "/api/payment-methods",
        queryClient,
        { method: "POST" },
      )
      const opened = await openPaddleTransactionCheckout({
        transactionId,
        theme: resolvedTheme === "dark" ? "dark" : "light",
      })
      if (!opened) {
        toast.add({
          title: UPGRADE_TEXT.checkoutLoadErrorTitle,
          description: UPGRADE_TEXT.checkoutLoadErrorDescription,
          type: "error",
        })
        resetOpening()
      }
    } catch {
      toast.add({
        title: PAYMENT_METHOD_UPDATE_TEXT.failedTitle,
        description: PAYMENT_METHOD_UPDATE_TEXT.failedDescription,
        type: "error",
      })
      resetOpening()
    }
  }, [isBusy, queryClient, resetOpening, resolvedTheme])

  return { openUpdate, isOpening, resetOpening }
}
