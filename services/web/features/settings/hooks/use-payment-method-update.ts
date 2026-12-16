"use client"

import { useCallback, useEffect, useRef, useState } from "react"

import { useQueryClient } from "@tanstack/react-query"
import { useTheme } from "next-themes"

import { toast } from "@/components/ui/toast"
import { fetchAuthedJson } from "@/features/settings/hooks/query-fetcher"
import type { PaymentMethodsResponse } from "@/features/settings/hooks/types"
import { paymentMethodSignature } from "@/features/settings/hooks/use-payment-methods"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"
import { pollUntilEntitled } from "@/features/upgrade/services/activation-polling"
import {
  openPaddleTransactionCheckout,
  registerTransactionCheckoutHandlers,
} from "@/features/upgrade/services/paddle"
import type { PaymentMethod } from "@/lib/users/types"

const UPDATE_TEXT = {
  startedTitle: "Updating your payment method",
  startedDescription: "Confirming your new payment details…",
  successTitle: "Payment method updated",
  successDescription: "Your new payment method will be used for future renewals.",
  slowTitle: "Still updating",
  slowDescription: "Your payment method was submitted — refresh in a moment to see it applied.",
  failedTitle: "Unable to update payment method",
  failedDescription: "We could not start the payment update. Please try again.",
} as const

type UpdateStatus = "idle" | "opening" | "updating"

export function usePaymentMethodUpdate(previousSignature: string | null) {
  const queryClient = useQueryClient()
  const { resolvedTheme } = useTheme()
  const [status, setStatus] = useState<UpdateStatus>("idle")
  const activatingRef = useRef(false)
  const previousSignatureRef = useRef(previousSignature)

  useEffect(() => {
    previousSignatureRef.current = previousSignature
  }, [previousSignature])

  const fetchMethods = useCallback(async (): Promise<PaymentMethod[]> => {
    return queryClient.fetchQuery({
      queryKey: ["payment-methods"],
      queryFn: () =>
        fetchAuthedJson<PaymentMethodsResponse>("/api/payment-methods", queryClient).then(
          (data) => data.paymentMethods,
        ),
      staleTime: 0,
    })
  }, [queryClient])

  const activate = useCallback(async () => {
    setStatus("updating")

    const previous = previousSignatureRef.current
    const updated = await pollUntilEntitled(async () => {
      const methods = await fetchMethods()
      const latest = methods[0]
      return Boolean(latest) && paymentMethodSignature(latest) !== previous
    })
    if (!updated) throw new Error("update-timeout")

    await queryClient.invalidateQueries({ queryKey: ["subscription"] })
    await queryClient.invalidateQueries({ queryKey: ["usage"] })
  }, [fetchMethods, queryClient])

  useEffect(() => {
    registerTransactionCheckoutHandlers({
      onCompleted: () => {
        if (activatingRef.current) return
        activatingRef.current = true

        const activation = activate()
        const tracked = toast.promise(activation, {
          loading: {
            title: UPDATE_TEXT.startedTitle,
            description: UPDATE_TEXT.startedDescription,
            type: "loading",
          },
          success: {
            title: UPDATE_TEXT.successTitle,
            description: UPDATE_TEXT.successDescription,
            type: "success",
          },
          error: {
            title: UPDATE_TEXT.slowTitle,
            description: UPDATE_TEXT.slowDescription,
            type: "warning",
          },
        })
        void tracked.catch(() => undefined)
        void activation.then(
          () => {
            activatingRef.current = false
            setStatus("idle")
          },
          () => {
            activatingRef.current = false
            setStatus("idle")
          },
        )
      },
      onClosed: () => {
        if (activatingRef.current) return
        setStatus("idle")
      },
    })

    return () => registerTransactionCheckoutHandlers(null)
  }, [activate])

  const openUpdate = useCallback(async () => {
    if (activatingRef.current) return
    setStatus("opening")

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
        setStatus("idle")
      }
    } catch {
      toast.add({
        title: UPDATE_TEXT.failedTitle,
        description: UPDATE_TEXT.failedDescription,
        type: "error",
      })
      setStatus("idle")
    }
  }, [queryClient, resolvedTheme])

  return { status, openUpdate }
}
