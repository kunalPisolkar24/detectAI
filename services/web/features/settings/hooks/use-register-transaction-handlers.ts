"use client"

import { useEffect } from "react"

import { registerTransactionCheckoutHandlers } from "@/features/upgrade/services/paddle"

export function useRegisterTransactionHandlers(onCompleted: () => void, onClosed: () => void) {
  useEffect(() => {
    registerTransactionCheckoutHandlers({ onCompleted, onClosed })

    return () => registerTransactionCheckoutHandlers(null)
  }, [onCompleted, onClosed])
}
