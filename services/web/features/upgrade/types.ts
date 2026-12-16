import type { Subscription, Usage } from "@/lib/users/types"

export type SubscriptionStatusTone = "brand" | "secondary" | "success" | "destructive" | "outline"

export interface SubscriptionStatusView {
  label: string
  tone: SubscriptionStatusTone
}

export interface UpgradeViewModel {
  currentPlanId: string
  status: SubscriptionStatusView | null
  scheduledCancellationDate: string | null
}

export interface ToUpgradeViewInput {
  usage: Usage
  subscription: Subscription | null
}

export type CheckoutStatus = "unconfigured" | "initializing" | "ready" | "activating"

export interface CheckoutCtaState {
  label: string
  disabled: boolean
}
