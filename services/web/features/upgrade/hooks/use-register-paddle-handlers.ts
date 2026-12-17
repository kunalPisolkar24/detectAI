"use client"

import { useEffect } from "react"

import { registerCheckoutHandlers } from "@/features/upgrade/services/paddle"

export function useRegisterPaddleHandlers(onCompleted: () => void, onClosed: () => void) {
  useEffect(() => {
    registerCheckoutHandlers({ onCompleted, onClosed })
  }, [onCompleted, onClosed])
}
