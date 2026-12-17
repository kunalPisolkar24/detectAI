"use client"

import { useCallback } from "react"

import type { PaymentMethodUpdateStatus } from "@/features/settings/hooks/billing/payment-method/types"
import { useOpenPaymentMethodUpdate } from "@/features/settings/hooks/billing/payment-method/use-open-payment-method-update"
import { usePaymentMethodUpdateActivation } from "@/features/settings/hooks/billing/payment-method/use-payment-method-update-activation"
import { useRegisterTransactionHandlers } from "@/features/settings/hooks/billing/use-register-transaction-handlers"

export function usePaymentMethodUpdate(previousSignature: string | null) {
  const {
    handleCompleted: activationHandleCompleted,
    handleClosed: activationHandleClosed,
    isUpdating,
  } = usePaymentMethodUpdateActivation({ previousSignature })
  const { openUpdate, isOpening, resetOpening } = useOpenPaymentMethodUpdate({
    isBusy: isUpdating,
  })

  const handleCompleted = useCallback(() => {
    resetOpening()
    activationHandleCompleted()
  }, [activationHandleCompleted, resetOpening])

  const handleClosed = useCallback(() => {
    activationHandleClosed()
    resetOpening()
  }, [activationHandleClosed, resetOpening])

  useRegisterTransactionHandlers(handleCompleted, handleClosed)

  const status: PaymentMethodUpdateStatus = isUpdating
    ? "updating"
    : isOpening
      ? "opening"
      : "idle"

  return { status, openUpdate }
}
