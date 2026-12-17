import type { Subscription } from "@/lib/users/types"

export type SubscriptionApiResponse = {
  subscription: Subscription | null
}

export type PaddleInitStatus = "initializing" | "ready" | "unconfigured"
