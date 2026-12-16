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
