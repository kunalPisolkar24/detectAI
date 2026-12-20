"use client"

import { useEffect } from "react"

import type { UseRegisterTransactionHandlersOptions } from "@/features/settings/hooks/interfaces"
import { registerTransactionCheckoutHandlers } from "@/features/upgrade/services/paddle"

export function useRegisterTransactionHandlers({
  onCompleted,
  onClosed,
}: UseRegisterTransactionHandlersOptions) {
  useEffect(() => {
    registerTransactionCheckoutHandlers({ onCompleted, onClosed })

    return () => registerTransactionCheckoutHandlers(null)
  }, [onCompleted, onClosed])
}
