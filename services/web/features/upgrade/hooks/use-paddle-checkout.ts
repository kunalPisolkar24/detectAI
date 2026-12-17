"use client"

import type { UsePaddleCheckoutOptions } from "@/features/upgrade/hooks/interfaces"
import { useCheckoutActivation } from "@/features/upgrade/hooks/use-checkout-activation"
import { useOpenPaddleCheckout } from "@/features/upgrade/hooks/use-open-paddle-checkout"
import { usePaddleInitialization } from "@/features/upgrade/hooks/use-paddle-initialization"
import { useRegisterPaddleHandlers } from "@/features/upgrade/hooks/use-register-paddle-handlers"
import type { CheckoutStatus } from "@/features/upgrade/types"

export function usePaddleCheckout({ onActivated, enabled }: UsePaddleCheckoutOptions) {
  const initStatus = usePaddleInitialization(enabled)
  const activation = useCheckoutActivation({ onActivated })
  const { openCheckout } = useOpenPaddleCheckout()

  useRegisterPaddleHandlers(activation.handleCheckoutCompleted, activation.handleCheckoutClosed)

  const status: CheckoutStatus = activation.isActivating ? "activating" : initStatus

  return { status, openCheckout }
}
