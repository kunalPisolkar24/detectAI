import type { PricingPlan } from "@/features/landing/interfaces"
import { UPGRADE_TEXT } from "@/features/upgrade/constants"
import type { CheckoutCtaState } from "@/features/upgrade/interfaces"
import type { CheckoutStatus } from "@/features/upgrade/types"

export function checkoutCtaState(plan: PricingPlan, status: CheckoutStatus): CheckoutCtaState {
  switch (status) {
    case "unconfigured":
      return { label: UPGRADE_TEXT.comingSoon, disabled: true }
    case "initializing":
      return { label: UPGRADE_TEXT.loadingCheckout, disabled: true }
    case "activating":
      return { label: UPGRADE_TEXT.activating, disabled: true }
    case "ready":
      return { label: plan.cta, disabled: false }
  }
}
