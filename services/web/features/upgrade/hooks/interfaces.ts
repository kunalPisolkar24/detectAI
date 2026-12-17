import type { PricingPlan } from "@/features/landing/interfaces"
import type { BillingCycle } from "@/features/landing/types"
import type { CheckoutCtaState } from "@/features/upgrade/interfaces"
import type { CheckoutStatus } from "@/features/upgrade/types"
import type { Usage } from "@/lib/users/types"

export interface UsePaddleCheckoutOptions {
  onActivated: () => void
  enabled: boolean
}

export interface UseCheckoutActivationOptions {
  onActivated: () => void
}

export interface UseUpgradeViewReturn {
  usage: Usage | null
  isPending: boolean
  error: Error | null
  onRetry: () => void
  onBack: () => void
  checkoutStatus: CheckoutStatus
  openCheckout: (planId: string, billingCycle: BillingCycle) => Promise<void>
  ctaStateForPlan: (plan: PricingPlan) => CheckoutCtaState
  showComingSoonNote: boolean
}
