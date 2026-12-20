"use client"

import { useCallback, useEffect, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"

import { toast } from "@/components/ui/toast"
import { PAYMENT_METHOD_UPDATE_TEXT } from "@/features/settings/hooks/billing/payment-method/errors"
import type {
  PaymentMethodUpdateActivationOptions,
  UsePaymentMethodUpdateActivationReturn,
} from "@/features/settings/hooks/billing/payment-method/interfaces"
import { fetchPaymentMethods } from "@/features/settings/services/billing/payment-methods"
import { paymentMethodSignature } from "@/features/settings/utils/billing/payment-method-signature"
import { pollUntilEntitled } from "@/features/upgrade/services/activation-polling"

export function usePaymentMethodUpdateActivation({
  previousSignature,
}: PaymentMethodUpdateActivationOptions): UsePaymentMethodUpdateActivationReturn {
  const queryClient = useQueryClient()
  const [isUpdating, setIsUpdating] = useState(false)
  const activatingRef = useRef(false)
  const previousSignatureRef = useRef(previousSignature)

  useEffect(() => {
    previousSignatureRef.current = previousSignature
  }, [previousSignature])

  const activate = useCallback(async () => {
    setIsUpdating(true)

    const previous = previousSignatureRef.current
    const updated = await pollUntilEntitled(async () => {
      const methods = await queryClient.fetchQuery({
        queryKey: ["payment-methods"],
        queryFn: () => fetchPaymentMethods(queryClient),
        staleTime: 0,
      })
      const latest = methods[0]
      return Boolean(latest) && paymentMethodSignature(latest) !== previous
    })
    if (!updated) throw new Error("update-timeout")

    await queryClient.invalidateQueries({ queryKey: ["payment-methods"] })
    await queryClient.invalidateQueries({ queryKey: ["subscription"] })
    await queryClient.invalidateQueries({ queryKey: ["usage"] })
  }, [queryClient])

  const handleCompleted = useCallback(() => {
    if (activatingRef.current) return
    activatingRef.current = true

    const activation = activate()
    const tracked = toast.promise(activation, {
      loading: {
        title: PAYMENT_METHOD_UPDATE_TEXT.startedTitle,
        description: PAYMENT_METHOD_UPDATE_TEXT.startedDescription,
        type: "loading",
      },
      success: {
        title: PAYMENT_METHOD_UPDATE_TEXT.successTitle,
        description: PAYMENT_METHOD_UPDATE_TEXT.successDescription,
        type: "success",
      },
      error: {
        title: PAYMENT_METHOD_UPDATE_TEXT.slowTitle,
        description: PAYMENT_METHOD_UPDATE_TEXT.slowDescription,
        type: "warning",
      },
    })
    void tracked.catch(() => undefined)
    void activation.then(
      () => {
        activatingRef.current = false
        setIsUpdating(false)
      },
      () => {
        activatingRef.current = false
        setIsUpdating(false)
      },
    )
  }, [activate])

  const handleClosed = useCallback(() => {
    if (activatingRef.current) return
    setIsUpdating(false)
  }, [])

  return { handleCompleted, handleClosed, isUpdating }
}
