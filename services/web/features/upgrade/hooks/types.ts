import type { Subscription } from "@/lib/users/types"

export type SubscriptionApiResponse = {
  subscription: Subscription | null
}

export interface UsePaddleCheckoutOptions {
  onActivated: () => void
}
